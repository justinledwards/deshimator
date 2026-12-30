#include <manifold/manifold.h>
#include <array>
#include <bit>
#include <cmath>
#include <cstdint>
#include <filesystem>
#include <fstream>
#include <iostream>
#include <map>
#include <stdexcept>
#include <string>
#include <vector>

using manifold::Manifold;
using manifold::MeshGL;
using manifold::OpType;

uint32_t readU32(std::istream& f) {
  unsigned char b[4]; if(!f.read(reinterpret_cast<char*>(b),4)) throw std::runtime_error("truncated STL");
  return uint32_t(b[0])|(uint32_t(b[1])<<8)|(uint32_t(b[2])<<16)|(uint32_t(b[3])<<24);
}
void writeU32(std::ostream& f,uint32_t n) {
  for(int k=0;k<4;k++) f.put(char((n>>(8*k))&255));
}
MeshGL load(const std::string& path) {
  std::ifstream f(path,std::ios::binary); if(!f) throw std::runtime_error("cannot read input");
  f.seekg(80); auto n=readU32(f);
  if(n<4||n>2000000||std::filesystem::file_size(path)!=84ull+50ull*n) throw std::runtime_error("requires bounded binary STL");
  MeshGL m; std::map<std::array<float,3>,uint64_t> lut;
  for(uint32_t i=0;i<n;i++) {
    for(int k=0;k<3;k++) readU32(f);
    for(int j=0;j<3;j++) {
      std::array<float,3> p;
      for(auto& x:p) {x=std::bit_cast<float>(readU32(f)); if(!std::isfinite(x)) throw std::runtime_error("nonfinite input");if(x==0)x=0;}
      auto [it,newv]=lut.emplace(p,lut.size());
      if(newv) for(auto x:p)m.vertProperties.push_back(x);
      m.triVerts.push_back(it->second);
    }
    if(f.get()==EOF||f.get()==EOF)throw std::runtime_error("truncated STL attribute");
  }
  return m;
}
void write(const std::string& path,const MeshGL& m) {
  if(m.NumTri()==0||m.NumTri()>2000000)throw std::runtime_error("empty or oversized output");
  if(std::filesystem::exists(path))throw std::runtime_error("refusing to overwrite output");
  std::ofstream f(path,std::ios::binary);
  std::array<char,80> header{};f.write(header.data(),80);writeU32(f,m.NumTri());
  for(size_t i=0;i<m.triVerts.size();i+=3){
    for(int k=0;k<3;k++)writeU32(f,0);
    for(int j=0;j<3;j++) for(int k=0;k<3;k++){
      auto x=float(m.vertProperties.at(m.triVerts[i+j]*m.numProp+k));
      if(!std::isfinite(x))throw std::runtime_error("nonfinite output");
      writeU32(f,std::bit_cast<uint32_t>(x));
    }
    f.put(0);f.put(0);
  }
  if(!f)throw std::runtime_error("write failed");
}
int main(int argc,char**argv){
  try {
    if(argc<4||argc>258)throw std::runtime_error("usage: union-helper output.stl input1.stl input2.stl ...");
    std::vector<Manifold> solids;
    for(int i=2;i<argc;i++){
      auto m=Manifold(load(argv[i]));
      if(m.Status()!=Manifold::Error::NoError||!(m.Volume()>0))throw std::runtime_error("input not a valid positive solid");
      solids.push_back(std::move(m));
    }
    auto result=Manifold::BatchBoolean(solids,OpType::Add);
    if(result.Status()!=Manifold::Error::NoError||!(result.Volume()>0))throw std::runtime_error("union kernel refused");
    write(argv[1],result.GetMeshGL());
    std::cout<<"triangles="<<result.NumTri()<<" volume="<<result.Volume()<<"\n";
  }catch(const std::exception& e){std::cerr<<e.what()<<"\n";return 1;}
}
