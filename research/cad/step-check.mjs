// Import in a fresh process so this check cannot accidentally see the pre-export shape.
import {readFile} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';
const {unwrap,importSTEP,isValid,getSolids}=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const s=unwrap(await importSTEP(new Blob([await readFile(process.argv[2])])));
const result={valid:isValid(s),solids:getSolids(s).length};
console.log(JSON.stringify(result));
if(!result.valid||result.solids!==1)process.exitCode=1;
