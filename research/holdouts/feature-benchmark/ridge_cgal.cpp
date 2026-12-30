// Independent CGAL ridge/crest-line baseline (separate process).
//
// Build with CGAL 6.1.1 headers (Ridges_3 + Jet_fitting_3 packages,
// GPL-3.0-or-later or commercial).  This benchmark source itself is only a
// standalone harness; it never links or imports the repository solver.
//
// Fixed algorithm / parameters (identical for every model, no tuning):
//  * load OBJ by file vertex indices (no position weld) or STL with exact
//    position weld;
//  * build CGAL::Surface_mesh (manifold triangle mesh);
//  * area-weighted vertex normals;
//  * local Monge jet fit (degree 3, Monge order 3) on the vertex's graph
//    2-ring neighborhood (expanded one ring at a time only until >=10 points
//    are available, or the connected component is exhausted); vertices with
//    <10 points or non-finite fit are marked skipped (zero curvature/derivative);
//  * orient the maximal principal direction field consistently across mesh
//    edges by propagating sign flips (which also negate third-order b0,b3);
//  * CGAL::Ridge_approximation with Ridge_order_3, mode crest
//    (compute_crest_ridges); no strength/length filtering, no smoothing.
#ifndef CGAL_EIGEN3_ENABLED
#define CGAL_EIGEN3_ENABLED
#endif
#include <CGAL/Simple_cartesian.h>
#include <CGAL/Surface_mesh.h>
#include <CGAL/Monge_via_jet_fitting.h>
#include <CGAL/Ridges.h>
#include <CGAL/barycenter.h>
#include <boost/graph/graph_traits.hpp>
#include <algorithm>
#include <array>
#include <chrono>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <cctype>
#include <fstream>
#include <iomanip>
#include <iostream>
#include <limits>
#include <map>
#include <sstream>
#include <string>
#include <vector>

using K = CGAL::Simple_cartesian<double>;
using Point = K::Point_3;
using Vector = K::Vector_3;
using SM = CGAL::Surface_mesh<Point>;
using VD = SM::Vertex_index;
using HD = SM::Halfedge_index;
using FD = SM::Face_index;

static double now_ms() {
    using namespace std::chrono;
    return duration_cast<duration<double, std::milli>>(
               steady_clock::now().time_since_epoch()).count();
}

struct MeshData {
    std::vector<Point> verts;
    std::vector<std::array<int, 3>> faces;
    std::string format;
};

static bool ends_with(const std::string &s, const std::string &suf) {
    if (s.size() < suf.size()) return false;
    return std::equal(suf.rbegin(), suf.rend(), s.rbegin(),
                      [](char a, char b) {
                          return std::tolower(static_cast<unsigned char>(a)) ==
                                 std::tolower(static_cast<unsigned char>(b));
                      });
}

static MeshData read_obj(const std::string &path) {
    MeshData m;
    m.format = "obj_indexed_no_position_weld";
    std::ifstream in(path);
    if (!in) throw std::runtime_error("cannot open OBJ");
    std::string line;
    while (std::getline(in, line)) {
        if (line.size() >= 2 && line[0] == 'v' && (line[1] == ' ' || line[1] == '\t')) {
            std::istringstream ss(line.substr(2));
            double x, y, z;
            if (ss >> x >> y >> z) m.verts.emplace_back(x, y, z);
        } else if (line.size() >= 2 && line[0] == 'f' && (line[1] == ' ' || line[1] == '\t')) {
            std::istringstream ss(line.substr(2));
            std::string tok;
            std::vector<int> idx;
            while (ss >> tok) {
                if (!tok.empty() && tok[0] == '#') break;
                size_t slash = tok.find('/');
                std::string a = slash == std::string::npos ? tok : tok.substr(0, slash);
                if (a.empty()) continue;
                int v = std::stoi(a);
                if (v < 0) v = static_cast<int>(m.verts.size()) + v;
                else v -= 1;
                idx.push_back(v);
            }
            for (size_t i = 1; i + 1 < idx.size(); ++i)
                m.faces.push_back({idx[0], idx[i], idx[i + 1]});
        }
    }
    return m;
}

static MeshData read_stl(const std::string &path) {
    MeshData m;
    m.format = "stl_exact_position_weld";
    std::ifstream in(path, std::ios::binary);
    if (!in) throw std::runtime_error("cannot open STL");
    in.seekg(0, std::ios::end);
    std::streamoff sz = in.tellg();
    in.seekg(0, std::ios::beg);
    std::vector<char> data(static_cast<size_t>(sz));
    if (sz > 0) in.read(data.data(), sz);
    uint32_t n = 0;
    bool binary = false;
    if (data.size() >= 84) {
        std::memcpy(&n, data.data() + 80, 4);
        if (84ULL + 50ULL * n == data.size()) binary = true;
    }
    std::map<std::array<double, 3>, int> lookup;
    auto add_vert = [&](double x, double y, double z) -> int {
        std::array<double, 3> key = {x, y, z};
        auto it = lookup.find(key);
        if (it != lookup.end()) return it->second;
        int id = static_cast<int>(m.verts.size());
        lookup[key] = id;
        m.verts.emplace_back(x, y, z);
        return id;
    };
    if (binary) {
        for (uint32_t i = 0; i < n; ++i) {
            const char *rec = data.data() + 84 + 50ULL * i;
            float f[9];
            std::memcpy(f, rec + 12, sizeof(f));
            int a = add_vert(f[0], f[1], f[2]);
            int b = add_vert(f[3], f[4], f[5]);
            int c = add_vert(f[6], f[7], f[8]);
            m.faces.push_back({a, b, c});
        }
    } else {
        std::ifstream tin(path);
        std::string line;
        std::vector<std::array<double, 3>> cur;
        while (std::getline(tin, line)) {
            std::istringstream ss(line);
            std::string tok;
            ss >> tok;
            if (tok == "vertex") {
                double x, y, z;
                if (ss >> x >> y >> z) {
                    cur.push_back({x, y, z});
                    if (cur.size() == 3) {
                        int a = add_vert(cur[0][0], cur[0][1], cur[0][2]);
                        int b = add_vert(cur[1][0], cur[1][1], cur[1][2]);
                        int c = add_vert(cur[2][0], cur[2][1], cur[2][2]);
                        m.faces.push_back({a, b, c});
                        cur.clear();
                    }
                }
            }
        }
    }
    return m;
}

static MeshData load_mesh(const std::string &path) {
    if (ends_with(path, ".obj")) return read_obj(path);
    if (ends_with(path, ".stl")) return read_stl(path);
    throw std::runtime_error("unsupported mesh extension (use .obj or .stl)");
}

static std::string json_escape(const std::string &s) {
    std::string out;
    for (char c : s) {
        if (c == '\\') out += "\\\\";
        else if (c == '"') out += "\\\"";
        else if (c == '\n') out += "\\n";
        else if (c == '\r') out += "\\r";
        else if (c == '\t') out += "\\t";
        else out += c;
    }
    return out;
}

static const char *ridge_type_name(CGAL::Ridge_type t) {
    switch (t) {
        case CGAL::MAX_ELLIPTIC_RIDGE: return "MAX_ELLIPTIC_RIDGE";
        case CGAL::MAX_HYPERBOLIC_RIDGE: return "MAX_HYPERBOLIC_RIDGE";
        case CGAL::MAX_CREST_RIDGE: return "MAX_CREST_RIDGE";
        case CGAL::MIN_ELLIPTIC_RIDGE: return "MIN_ELLIPTIC_RIDGE";
        case CGAL::MIN_HYPERBOLIC_RIDGE: return "MIN_HYPERBOLIC_RIDGE";
        case CGAL::MIN_CREST_RIDGE: return "MIN_CREST_RIDGE";
        default: return "NO_RIDGE";
    }
}

struct OutCurve {
    std::vector<Point> pts;
    bool closed = false;
    double length = 0.0;
    double strength = 0.0;
    std::string type;
};

int main(int argc, char **argv) {
    std::string in_path, out_path, mode = "crest";
    int min_rings = 2;
    for (int i = 1; i < argc; ++i) {
        std::string a = argv[i];
        if (a == "--in" && i + 1 < argc) in_path = argv[++i];
        else if (a == "--out" && i + 1 < argc) out_path = argv[++i];
        else if (a == "--mode" && i + 1 < argc) mode = argv[++i];
        else if (a == "--min-rings" && i + 1 < argc) min_rings = std::stoi(argv[++i]);
    }
    if (in_path.empty()) {
        std::cerr << "--in is required\n";
        return 2;
    }
    if (mode != "crest" && mode != "max" && mode != "min" && mode != "maxmin") {
        std::cerr << "unsupported mode\n";
        return 2;
    }

    double t0 = now_ms();
    MeshData md;
    try {
        md = load_mesh(in_path);
    } catch (const std::exception &e) {
        std::cerr << e.what() << "\n";
        return 1;
    }
    double t_load = now_ms();

    SM sm;
    std::vector<VD> vdesc(md.verts.size());
    for (size_t i = 0; i < md.verts.size(); ++i) vdesc[i] = sm.add_vertex(md.verts[i]);
    size_t skipped_faces = 0;
    for (const auto &f : md.faces) {
        if (f[0] < 0 || f[1] < 0 || f[2] < 0 ||
            static_cast<size_t>(f[0]) >= vdesc.size() ||
            static_cast<size_t>(f[1]) >= vdesc.size() ||
            static_cast<size_t>(f[2]) >= vdesc.size()) {
            ++skipped_faces;
            continue;
        }
        FD fd = sm.add_face(vdesc[f[0]], vdesc[f[1]], vdesc[f[2]]);
        if (fd == SM::null_face()) ++skipped_faces;
    }
    double t_build = now_ms();
    if (skipped_faces > 0) {
        // CGAL Surface_mesh cannot represent non-manifold/winding-bad input.
        // Report the refusal honestly instead of silently modifying the mesh.
        std::ostringstream os;
        os << std::setprecision(17);
        os << "{\"method\":\"cgal_ridges_crest\",\"input\":\"" << json_escape(in_path)
           << "\",\"supported\":false,\"rejection_reason\":\"surface_mesh_add_face_failed\","
           << "\"stats\":{\"input_vertices\":" << md.verts.size()
           << ",\"input_faces\":" << md.faces.size()
           << ",\"skipped_faces\":" << skipped_faces << "},\"guides\":[]}";
        if (!out_path.empty()) {
            std::ofstream of(out_path);
            of << os.str() << "\n";
        } else {
            std::cout << os.str() << "\n";
        }
        return 0;
    }

    const int nv = static_cast<int>(sm.number_of_vertices());
    std::vector<int> vidx(nv, -1);
    {
        std::map<VD, int> mp;
        int k = 0;
        for (VD v : sm.vertices()) {
            mp[v] = k;
            vidx[k] = static_cast<int>(v);
            ++k;
        }
    }
    // BMAP helpers: store per-vertex data indexed by vertex descriptor integer.
    auto desc_of = [&](int i) -> VD { return VD(static_cast<size_t>(i)); };

    // Area-weighted vertex normals from Surface_mesh faces.
    std::vector<Vector> vnorm(nv, Vector(0, 0, 0));
    for (FD f : sm.faces()) {
        auto h = sm.halfedge(f);
        VD a = sm.source(h), b = sm.target(h), c = sm.target(sm.next(h));
        Vector pa = sm.point(a) - CGAL::ORIGIN;
        Vector pb = sm.point(b) - CGAL::ORIGIN;
        Vector pc = sm.point(c) - CGAL::ORIGIN;
        Vector n = CGAL::cross_product(pb - pa, pc - pa);
        vnorm[vidx[a]] += n;
        vnorm[vidx[b]] += n;
        vnorm[vidx[c]] += n;
    }
    for (int i = 0; i < nv; ++i) {
        double l = std::sqrt(vnorm[i] * vnorm[i]);
        if (l > 1e-300) vnorm[i] = vnorm[i] / l;
        else vnorm[i] = Vector(0, 0, 1);
    }

    // Vertex adjacency.
    std::vector<std::vector<int>> nbr(nv);
    for (auto e : sm.edges()) {
        HD h = sm.halfedge(e);
        VD a = sm.source(h), b = sm.target(h);
        int ia = vidx[a], ib = vidx[b];
        nbr[ia].push_back(ib);
        nbr[ib].push_back(ia);
    }
    for (auto &v : nbr) {
        std::sort(v.begin(), v.end());
        v.erase(std::unique(v.begin(), v.end()), v.end());
    }
    double t_adj = now_ms();

    // Local Monge jet fitting on fixed 2-ring neighborhoods (expand until >=10
    // points or the component is exhausted).
    std::vector<double> k1(nv, 0.0), k2(nv, 0.0), b0(nv, 0.0), b3(nv, 0.0);
    std::vector<Vector> d1(nv, Vector(0, 0, 0)), d2(nv, Vector(0, 0, 0));
    std::vector<char> has_jet(nv, 0);
    std::vector<int32_t> seen(nv, -1);
    int32_t epoch = 0;
    long jets_ok = 0, jets_small = 0, jets_nonfinite = 0;
    for (int vi = 0; vi < nv; ++vi) {
        ++epoch;
        std::vector<int> frontier = {vi};
        std::vector<int> hood = {vi};
        seen[vi] = epoch;
        int rings = 0;
        while (static_cast<int>(hood.size()) < 10) {
            if (frontier.empty()) break;
            if (rings >= min_rings && static_cast<int>(hood.size()) >= 10) break;
            std::vector<int> next;
            for (int u : frontier) {
                for (int w : nbr[u]) {
                    if (seen[w] != epoch) {
                        seen[w] = epoch;
                        next.push_back(w);
                    }
                }
            }
            if (next.empty()) break;
            hood.insert(hood.end(), next.begin(), next.end());
            frontier = next;
            ++rings;
            // Stop after reaching min_rings unless still under 10 points.
            if (rings >= min_rings && static_cast<int>(hood.size()) >= 10) break;
        }
        std::sort(hood.begin(), hood.end());
        if (static_cast<int>(hood.size()) < 10) {
            ++jets_small;
            continue;
        }
        std::vector<Point> pts;
        pts.reserve(hood.size());
        for (int w : hood) pts.push_back(sm.point(desc_of(w)));
        try {
            CGAL::Monge_via_jet_fitting<K, K> monge;
            auto mf = monge(pts.begin(), pts.end(), 3, 3);
            double cond = monge.condition_number();
            double ka = mf.principal_curvatures(0);
            double kb = mf.principal_curvatures(1);
            double bb0 = mf.third_order_coefficients(0);
            double bb3 = mf.third_order_coefficients(3);
            Vector dd1 = mf.maximal_principal_direction();
            Vector dd2 = mf.minimal_principal_direction();
            bool finite = std::isfinite(cond) && std::isfinite(ka) && std::isfinite(kb) &&
                          std::isfinite(bb0) && std::isfinite(bb3) &&
                          std::isfinite(dd1.x()) && std::isfinite(dd1.y()) && std::isfinite(dd1.z()) &&
                          std::isfinite(dd2.x()) && std::isfinite(dd2.y()) && std::isfinite(dd2.z());
            if (!finite) {
                ++jets_nonfinite;
                continue;
            }
            mf.comply_wrt_given_normal(vnorm[vi]);
            k1[vi] = mf.principal_curvatures(0);
            k2[vi] = mf.principal_curvatures(1);
            b0[vi] = mf.third_order_coefficients(0);
            b3[vi] = mf.third_order_coefficients(3);
            d1[vi] = mf.maximal_principal_direction();
            d2[vi] = mf.minimal_principal_direction();
            has_jet[vi] = 1;
            ++jets_ok;
        } catch (...) {
            ++jets_nonfinite;
            continue;
        }
    }
    double t_jet = now_ms();
    // Deterministic fallback tangent frame for vertices with a zero/degenerate
    // principal direction (planar/umbilic or skipped jet).  b0,b3 stay zero
    // for skipped jets; this only avoids a zero directional vector in CGAL's
    // ridge crossing tests.
    long fallback_frames = 0;
    for (int vi = 0; vi < nv; ++vi) {
        double n1 = std::sqrt(d1[vi] * d1[vi]);
        double n2 = std::sqrt(d2[vi] * d2[vi]);
        if (!has_jet[vi] || n1 < 1e-12 || n2 < 1e-12) {
            Vector n = vnorm[vi];
            double ln = std::sqrt(n * n);
            if (ln > 1e-300) n = n / ln; else n = Vector(0, 0, 1);
            Vector a(1, 0, 0);
            if (std::fabs(n * a) > 0.9) a = Vector(0, 1, 0);
            Vector t = a - n * (a * n);
            double lt = std::sqrt(t * t);
            if (lt < 1e-300) { a = Vector(0, 0, 1); t = a - n * (a * n); lt = std::sqrt(t * t); }
            t = t / lt;
            Vector u = CGAL::cross_product(n, t);
            d1[vi] = t;
            d2[vi] = u;
            if (!has_jet[vi]) { b0[vi] = 0.0; b3[vi] = 0.0; }
            ++fallback_frames;
        } else {
            d1[vi] = d1[vi] / n1;
            d2[vi] = d2[vi] / n2;
        }
    }
    double t_jet_frames = now_ms();

    // Orient maximal principal directions consistently over mesh adjacency.
    std::vector<char> visited_orient(nv, 0);
    std::vector<int> stack;
    for (int start = 0; start < nv; ++start) {
        if (visited_orient[start]) continue;
        visited_orient[start] = 1;
        stack.clear();
        stack.push_back(start);
        while (!stack.empty()) {
            int u = stack.back();
            stack.pop_back();
            for (int w : nbr[u]) {
                if (visited_orient[w]) continue;
                visited_orient[w] = 1;
                if ((d1[u] * d1[w]) < 0.0) {
                    d1[w] = -d1[w];
                    d2[w] = -d2[w];
                    b0[w] = -b0[w];
                    b3[w] = -b3[w];
                }
                stack.push_back(w);
            }
        }
    }
    double t_orient = now_ms();

    // CGAL 6.1.1 Ridges_3 postcondition requires 0 or 2 crossed edges per
    // facet.  Exact zero extremalities b0/b3 on planar/umbilic vertices can
    // yield a one-crossed-edge facet (two zero-b vertices + one non-zero-b
    // vertex).  Deterministic fixed numerical floor (scale relative to the
    // mesh maximum |b|) avoids the exact-zero corner case; it is not a
    // strength filter and does not alter non-zero derivatives.
    double max_abs_b = 0.0;
    for (int i = 0; i < nv; ++i) {
        max_abs_b = std::max(max_abs_b, std::fabs(b0[i]));
        max_abs_b = std::max(max_abs_b, std::fabs(b3[i]));
    }
    double b_floor = 1e-12 * std::max(max_abs_b, 1e-30);
    long regularized_extremalities = 0;
    for (int i = 0; i < nv; ++i) {
        if (b0[i] == 0.0 || std::fabs(b0[i]) < b_floor) {
            b0[i] = (b0[i] < 0.0) ? -b_floor : b_floor;
            ++regularized_extremalities;
        }
        if (b3[i] == 0.0 || std::fabs(b3[i]) < b_floor) {
            b3[i] = (b3[i] < 0.0) ? -b_floor : b_floor;
            ++regularized_extremalities;
        }
    }

    using FTMap = SM::Property_map<VD, double>;
    using VecMap = SM::Property_map<VD, Vector>;
    auto k1m = sm.add_property_map<VD, double>("v:k1", 0.0).first;
    auto k2m = sm.add_property_map<VD, double>("v:k2", 0.0).first;
    auto b0m = sm.add_property_map<VD, double>("v:b0", 0.0).first;
    auto b3m = sm.add_property_map<VD, double>("v:b3", 0.0).first;
    auto d1m = sm.add_property_map<VD, Vector>("v:d1", Vector(0, 0, 0)).first;
    auto d2m = sm.add_property_map<VD, Vector>("v:d2", Vector(0, 0, 0)).first;
    auto p1m = sm.add_property_map<VD, double>("v:p1", 0.0).first;
    auto p2m = sm.add_property_map<VD, double>("v:p2", 0.0).first;
    for (int i = 0; i < nv; ++i) {
        VD v = desc_of(i);
        put(k1m, v, k1[i]);
        put(k2m, v, k2[i]);
        put(b0m, v, b0[i]);
        put(b3m, v, b3[i]);
        put(d1m, v, d1[i]);
        put(d2m, v, d2[i]);
        put(p1m, v, 0.0);
        put(p2m, v, 0.0);
    }

    // Diagnostic pre-scan of the CGAL crossing predicate (reported on stderr
    // only for debugging; never changes the algorithm).
    if (std::getenv("RIDGE_DEBUG")) {
        auto xing = [&](VD vp, VD vq, bool maxmode) -> bool {
            const Vector &dp = maxmode ? d1[vidx[vp]] : d2[vidx[vp]];
            const Vector &dq = maxmode ? d1[vidx[vq]] : d2[vidx[vq]];
            double bp = maxmode ? b0[vidx[vp]] : b3[vidx[vp]];
            double bq = maxmode ? b0[vidx[vq]] : b3[vidx[vq]];
            double sign = 0.0;
            if (bp == 0.0 && bq == 0.0) return false;
            if (bp == 0.0 && bq != 0.0) sign = (dp * dq) * bq;
            else if (bp != 0.0 && bq == 0.0) sign = (dp * dq) * bp;
            else sign = (dp * dq) * bp * bq;
            return sign < 0.0;
        };
        long single200 = 0, single300 = 0, nonregular = 0, totalf = 0;
        long dotzero = 0;
        for (FD f : sm.faces()) {
            auto h = sm.halfedge(f);
            VD v1 = sm.target(h), v2 = sm.target(sm.next(h)), v3 = sm.target(sm.next(sm.next(h)));
            if ((d1[vidx[v1]] * d1[vidx[v2]] < 0.0) ||
                (d1[vidx[v1]] * d1[vidx[v3]] < 0.0) ||
                (d1[vidx[v2]] * d1[vidx[v3]] < 0.0)) ++nonregular;
            for (int mm = 0; mm < 2; ++mm) {
                bool c1 = xing(v1, v2, mm == 0), c2 = xing(v2, v3, mm == 0), c3 = xing(v3, v1, mm == 0);
                int cnt = (int)c1 + (int)c2 + (int)c3;
                if (cnt == 1) {
                    if (mm == 0) ++single200; else ++single300;
                }
            }
            ++totalf;
        }
        for (size_t a = 0; a < nv; ++a)
            for (int b : nbr[a])
                if (a < (size_t)b && std::fabs(d1[a] * d1[b]) < 1e-9) ++dotzero;
        std::cerr << "debug faces=" << totalf << " nonregular_dotneg=" << nonregular
                  << " single_b0=" << single200 << " single_b3=" << single300
                  << " nearzero_dots=" << dotzero << " fallback=" << fallback_frames << "\n";
    }

    std::vector<CGAL::Ridge_line<SM> *> raw_lines;
    {
        CGAL::Ridge_approximation<SM, FTMap, VecMap> ridge(
            sm, k1m, k2m, b0m, b3m, d1m, d2m, p1m, p2m);
        auto back = std::back_inserter(raw_lines);
        if (mode == "crest") {
            ridge.compute_crest_ridges(back, CGAL::Ridge_order_3);
        } else if (mode == "max") {
            ridge.compute_max_ridges(back, CGAL::Ridge_order_3);
        } else if (mode == "min") {
            ridge.compute_min_ridges(back, CGAL::Ridge_order_3);
        } else {
            ridge.compute_max_ridges(back, CGAL::Ridge_order_3);
            ridge.compute_min_ridges(back, CGAL::Ridge_order_3);
        }
    }
    double t_ridge = now_ms();

    // bounding box diagonal
    double minx = 1e300, miny = 1e300, minz = 1e300;
    double maxx = -1e300, maxy = -1e300, maxz = -1e300;
    for (int i = 0; i < nv; ++i) {
        const Point &p = sm.point(desc_of(i));
        minx = std::min(minx, p.x()); maxx = std::max(maxx, p.x());
        miny = std::min(miny, p.y()); maxy = std::max(maxy, p.y());
        minz = std::min(minz, p.z()); maxz = std::max(maxz, p.z());
    }
    double diag = std::sqrt((maxx - minx) * (maxx - minx) +
                            (maxy - miny) * (maxy - miny) +
                            (maxz - minz) * (maxz - minz));

    std::vector<OutCurve> curves;
    std::map<std::string, int> type_counts;
    for (auto *rl : raw_lines) {
        if (!rl) continue;
        OutCurve oc;
        oc.type = ridge_type_name(rl->line_type());
        oc.strength = rl->strength();
        for (const auto &rhe : *rl->line()) {
            HD he = rhe.first;
            double coord = rhe.second;
            VD vp = sm.target(sm.opposite(he));
            VD vq = sm.target(he);
            Point p = sm.point(vp);
            Point q = sm.point(vq);
            Point r = CGAL::barycenter(p, coord, q);
            if (!oc.pts.empty()) {
                Point last = oc.pts.back();
                double dx = r.x() - last.x(), dy = r.y() - last.y(), dz = r.z() - last.z();
                if (dx * dx + dy * dy + dz * dz <= 1e-24) continue;
            }
            oc.pts.push_back(r);
        }
        if (oc.pts.size() >= 2) {
            double gx = oc.pts.front().x() - oc.pts.back().x();
            double gy = oc.pts.front().y() - oc.pts.back().y();
            double gz = oc.pts.front().z() - oc.pts.back().z();
            double gap = std::sqrt(gx * gx + gy * gy + gz * gz);
            if (oc.pts.size() >= 3 && diag > 0 && gap <= 1e-6 * diag) {
                oc.closed = true;
                oc.pts.pop_back();
            }
            int nseg = static_cast<int>(oc.pts.size()) - 1 + (oc.closed ? 1 : 0);
            double len = 0.0;
            for (size_t i = 0; i + 1 < oc.pts.size(); ++i) {
                double dx = oc.pts[i + 1].x() - oc.pts[i].x();
                double dy = oc.pts[i + 1].y() - oc.pts[i].y();
                double dz = oc.pts[i + 1].z() - oc.pts[i].z();
                len += std::sqrt(dx * dx + dy * dy + dz * dz);
            }
            if (oc.closed && oc.pts.size() >= 2) {
                double dx = oc.pts.front().x() - oc.pts.back().x();
                double dy = oc.pts.front().y() - oc.pts.back().y();
                double dz = oc.pts.front().z() - oc.pts.back().z();
                len += std::sqrt(dx * dx + dy * dy + dz * dz);
            }
            oc.length = len;
            (void)nseg;
            type_counts[oc.type]++;
            curves.push_back(std::move(oc));
        }
        delete rl;
    }
    double t_output = now_ms();

    double total_length = 0.0;
    long total_cp = 0, total_segs = 0, closed_count = 0;
    for (const auto &c : curves) {
        total_length += c.length;
        total_cp += static_cast<long>(c.pts.size());
        total_segs += static_cast<long>(c.pts.size()) - 1 + (c.closed ? 1 : 0);
        if (c.closed) ++closed_count;
    }

    std::ostringstream os;
    os << std::setprecision(17);
    os << "{";
    os << "\"method\":\"cgal_ridges_" << mode << "\",";
    os << "\"input\":\"" << json_escape(in_path) << "\",";
    os << "\"supported\":true,";
    os << "\"parameters\":{";
    os << "\"cgal_version\":\"6.1.1-2\",";
    os << "\"mode\":\"" << mode << "\",";
    os << "\"jet_degree\":3,\"monge_order\":3,";
    os << "\"neighborhood\":{\"initial_rings\":" << min_rings
       << ",\"min_points\":10,\"expansion\":\"one ring until >=10 points or component exhausted\"},";
    os << "\"ridge_order\":3,";
    os << "\"principal_direction_orientation\":\"BFS sign propagation over mesh edges; flip d1,d2 and negate b0,b3\",";
    os << "\"zero_extremality_regularization\":\"abs(b)<1e-12*max|b| floored to +-floor (CGAL 0/2-crossing postcondition)\",";
    os << "\"strength_filter\":\"none\",\"length_filter\":\"none\",\"smoothing\":\"jet-fit only\"";
    os << "},";
    os << "\"diagonal\":" << diag << ",";
    os << "\"stats\":{";
    os << "\"vertices\":" << nv << ",\"faces\":" << sm.number_of_faces()
       << ",\"skipped_faces\":" << skipped_faces
       << ",\"jets_fitted\":" << jets_ok
       << ",\"jets_skipped_small_neighborhood\":" << jets_small
       << ",\"jets_skipped_nonfinite\":" << jets_nonfinite
       << ",\"fallback_frames\":" << fallback_frames
       << ",\"regularized_extremalities\":" << regularized_extremalities
       << ",\"ridge_lines_total\":" << curves.size()
       << ",\"closed_loops\":" << closed_count << ",\"ridge_types\":{";
    bool first_type = true;
    for (const auto &kv : type_counts) {
        if (!first_type) os << ",";
        first_type = false;
        os << "\"" << kv.first << "\":" << kv.second;
    }
    os << "}},";
    os << "\"guide_count\":" << curves.size() << ",";
    os << "\"closed_loops\":" << closed_count << ",";
    os << "\"total_length\":" << total_length << ",";
    os << "\"total_control_points\":" << total_cp << ",";
    os << "\"total_segments\":" << total_segs << ",";
    os << "\"compact_bytes_double_xyz\":" << (24 * total_cp) << ",";
    os << "\"guides\":[";
    for (size_t i = 0; i < curves.size(); ++i) {
        const auto &c = curves[i];
        if (i) os << ",";
        os << "{\"id\":" << i << ",\"kind\":\"polyline\",\"closed\":"
           << (c.closed ? "true" : "false")
           << ",\"source\":\"cgal_ridge_" << mode << "\",\"ridge_type\":\""
           << c.type << "\",\"strength\":" << c.strength << ",\"points\":[";
        for (size_t j = 0; j < c.pts.size(); ++j) {
            if (j) os << ",";
            os << "[" << c.pts[j].x() << "," << c.pts[j].y() << "," << c.pts[j].z() << "]";
        }
        long segs = static_cast<long>(c.pts.size()) - 1 + (c.closed ? 1 : 0);
        os << "],\"length\":" << c.length
           << ",\"control_points\":" << c.pts.size()
           << ",\"segments\":" << segs << "}";
    }
    os << "],";
    os << "\"timings\":{";
    os << "\"load_weld_ms\":" << (t_load - t0) << ",";
    os << "\"surface_mesh_build_ms\":" << (t_build - t_load) << ",";
    os << "\"normals_adjacency_ms\":" << (t_adj - t_build) << ",";
    os << "\"monge_jet_fit_ms\":" << (t_jet - t_adj) << ",";
    os << "\"fallback_frames_ms\":" << (t_jet_frames - t_jet) << ",";
    os << "\"orient_field_ms\":" << (t_orient - t_jet_frames) << ",";
    os << "\"ridge_extract_ms\":" << (t_ridge - t_orient) << ",";
    os << "\"output_build_ms\":" << (t_output - t_ridge) << ",";
    os << "\"internal_total_ms\":" << (t_output - t0);
    os << "}}";

    if (!out_path.empty()) {
        std::ofstream of(out_path);
        of << os.str() << "\n";
    } else {
        std::cout << os.str() << "\n";
    }
    return 0;
}
