// Renders diagrams with a checkout of obsidianmd/pele, straight from its TypeScript sources and
// without installing anything. Reads one JSON case per line and writes one JSON result per line.
//
//   node upstream.mjs path/to/pele < cases.jsonl > results.jsonl
import { registerHooks, stripTypeScriptTypes } from 'node:module';
import { existsSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const root = pathToFileURL(resolve(process.argv[2]) + '/').href;

// Node strips types but does not compile, so enums and parameter properties are rewritten first.
function compile(source) {
  source = source.replace(/(export )?(?:const )?enum (\w+) \{([^}]*)\}/g, (_, exported = '', name, body) => {
    let next = 0;
    const members = body
      .replace(/\/\/.*$/gm, '')
      .split(',')
      .map((member) => member.trim())
      .filter(Boolean)
      .map((member) => {
        const [key, value] = member.split('=').map((part) => part.trim());
        const v = value === undefined ? next : Function(`return ${value}`)();
        next = v + 1;
        return `${key}: ${JSON.stringify(v)}`;
      });
    return `${exported}const ${name} = {${members.join(',')}};`;
  });
  source = source.replace(
    /constructor\(((?:[^()]|\([^()]*\))*)\)\s*\{(\s*super\([^;]*\);)?/g,
    (whole, params, superCall = '') => {
      const properties = [];
      const plain = params.replace(/(^|,)(\s*)(?:(?:private|public|protected|readonly)\s+)+(\w+)/g, (_, comma, space, name) => {
        properties.push(name);
        return comma + space + name;
      });
      if (properties.length === 0) return whole;
      return `constructor(${plain}) {${superCall}${properties.map((name) => `this.${name}=${name};`).join('')}`;
    }
  );
  return stripTypeScriptTypes(source, { mode: 'strip' });
}

registerHooks({
  resolve(specifier, context, next) {
    if (specifier.startsWith('.') && specifier.endsWith('.js') && context.parentURL?.startsWith(root)) {
      const url = new URL(specifier.slice(0, -3) + '.ts', context.parentURL);
      if (existsSync(fileURLToPath(url))) return { url: url.href, format: 'module', shortCircuit: true };
    }
    return next(specifier, context);
  },
  load(url, context, next) {
    if (!url.startsWith(root)) return next(url, context);
    const source = readFileSync(fileURLToPath(url), 'utf8');
    if (url.endsWith('.json')) {
      return { format: 'module', shortCircuit: true, source: `export const { version } = ${source};` };
    }
    return url.endsWith('.ts') ? { format: 'module', shortCircuit: true, source: compile(source) } : next(url, context);
  },
});

const { render } = await import(new URL('src/index.ts', root).href);
const now = new Date(Date.UTC(2026, 0, 15, 12));
const out = [];
for (const line of readFileSync(0, 'utf8').split('\n').filter(Boolean)) {
  const { source, options } = JSON.parse(line);
  let result;
  try {
    const { svg, width, height, links } = render(source, { ...options, now });
    result = { svg, width, height, links };
  } catch (error) {
    // Only a PeleError has a code. Anything else is a failure of this loader or of upstream.
    result = { error: String(error?.message), code: error?.code ?? '', crash: error?.code === undefined };
  }
  out.push(JSON.stringify(result));
}
process.stdout.write(out.join('\n') + '\n');
