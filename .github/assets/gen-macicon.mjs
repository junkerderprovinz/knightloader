// Composes desktop/build/appicon.icon, the Mac app's icon, from the logo. It is
// an Icon Composer document: macOS 26 and later draw the tile, the shadows and
// the dark, clear and tinted versions from its layers, and scripts/desktop.mjs
// has Xcode render flat ones from it for older systems. Every other icon comes
// from gen-appicon.mjs.
// Run: node .github/assets/gen-macicon.mjs
// Open the result in Icon Composer afterwards to check all six appearances.
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const REPO = join(dirname(fileURLToPath(import.meta.url)), "../..");
const OUT = join(REPO, "desktop/build/appicon.icon");
const LOGO = readFileSync(join(REPO, ".github/assets/logo.svg"), "utf8");

const SIZE = 1024;
const BG = "#161616"; // the container icon's ground
const FIELD = "#3A3A3A"; // inside the shield, which the logo leaves open
const SCALE = 0.84;

const viewBox = LOGO.match(/viewBox="0 0 ([\d.]+) ([\d.]+)"/);
if (!viewBox) throw new Error("logo.svg: no viewBox found");
const x = (SIZE - viewBox[1] * SCALE) / 2, y = (SIZE - viewBox[2] * SCALE) / 2;

// The logo is two groups, the sword and the shield's rim, and the sword's first
// group is the blade with the shadow the guard throws on it.
const fills = Object.fromEntries([...LOGO.matchAll(/\.(cls-\d+)\s*\{\s*fill:\s*(#\w+)/g)].map((m) => [m[1], m[2]]));
const [, sword, rim, ...others] = LOGO.split(/^ {4}<g>$/m);
const [, blade, ...hilt] = (sword ?? "").split(/^ {6}<g>$/m);
if (!rim || others.length || !hilt.length) throw new Error("logo.svg: the groups are not the sword and the rim any more");

const shapes = (svg) => svg.match(/<(path|polygon|circle)\b[^>]*\/>/g)
  .map((shape) => shape.replace(/class="(cls-\d+)"/, (_, name) => `fill="${fills[name]}"`))
  .join("\n");

const field = `<path fill="${FIELD}" d="M50,190 C140,160 250,137 349.55,133 C449,137 559,160 649.1,190 V512.47 C649.1,696 520,757 380,833 L349.55,850 L319,833 C179,757 50,696 50,512.47 Z"/>`;

const layers = {
  hilt: shapes(hilt.join("")),
  blade: shapes(blade),
  rim: shapes(rim),
  field,
};

const group = (names, shadow, translucency = 0) => ({
  layers: names.map((name) => ({ "image-name": `${name}.svg`, name })),
  shadow: { kind: "neutral", opacity: shadow },
  specular: true,
  translucency: { enabled: translucency > 0, value: translucency },
});

const channels = BG.match(/\w\w/g).map((c) => (parseInt(c, 16) / 255).toFixed(5));
const icon = {
  fill: { solid: `extended-srgb:${channels.join(",")},1.00000` },
  // Front to back.
  groups: [group(["hilt", "blade"], 0.6), group(["rim"], 0.5), group(["field"], 0.3, 0.4)],
  "supported-platforms": { squares: ["macOS"] },
};

rmSync(OUT, { recursive: true, force: true });
mkdirSync(join(OUT, "Assets"), { recursive: true });
for (const [name, body] of Object.entries(layers)) {
  writeFileSync(join(OUT, "Assets", `${name}.svg`), `<svg xmlns="http://www.w3.org/2000/svg" width="${SIZE}" height="${SIZE}" viewBox="0 0 ${SIZE} ${SIZE}">
<g transform="translate(${x.toFixed(3)} ${y.toFixed(3)}) scale(${SCALE})">
${body}
</g>
</svg>
`);
}
writeFileSync(join(OUT, "icon.json"), JSON.stringify(icon, null, 2) + "\n");
console.log("wrote desktop/build/appicon.icon");
