// Maps product name keywords to pokemontcg.io set codes for logo/symbol images.
const SET_CODES: [RegExp, string][] = [
  [/black bolt/i, "sv10"],
  [/destined rivals/i, "sv9pt5"],
  [/journey together/i, "sv9"],
  [/prismatic evolutions/i, "sv8pt5"],
  [/surging sparks/i, "sv8"],
  [/stellar crown/i, "sv7"],
  [/shrouded fable/i, "sv6pt5"],
  [/twilight masquerade/i, "sv6"],
  [/temporal forces/i, "sv5"],
  [/paldean fates/i, "sv4pt5"],
  [/paradox rift/i, "sv4"],
  [/scarlet.*violet.*151|^151\b/i, "sv3pt5"],
  [/obsidian flames/i, "sv3"],
  [/paldea evolved/i, "sv2"],
  [/scarlet.*violet/i, "sv1"],
];

export function getSetCode(name: string): string | null {
  for (const [pattern, code] of SET_CODES) {
    if (pattern.test(name)) return code;
  }
  return null;
}

export function getSetLogoUrl(name: string): string | null {
  const code = getSetCode(name);
  return code ? `https://images.pokemontcg.io/${code}/logo.png` : null;
}

export function getSetSymbolUrl(name: string): string | null {
  const code = getSetCode(name);
  return code ? `https://images.pokemontcg.io/${code}/symbol.png` : null;
}
