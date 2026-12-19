/**
 * generateSecretValue - a value worth keeping, made on the spot
 *
 * For sensitive single-line fields (a password, an API key): the one
 * reflex every secrets product trains. Generated in the page with
 * WebCrypto — the value never exists server-side until it's stored
 * like any other.
 *
 * Two kinds (Slice 9.2): characters, from the sets you pick, or a
 * passphrase of words from the EFF list (./wordlist). The character sets
 * omit the characters people misread and mistype (0/O, 1/l/I), because
 * these values get transcribed by humans into login forms. Every pick is
 * uniform: rejection sampling, never a plain `%`, which would favor the
 * front of the set.
 */

export const CHARACTER_SETS = {
  uppercase: "ABCDEFGHJKLMNPQRSTUVWXYZ",
  lowercase: "abcdefghijkmnopqrstuvwxyz",
  digits: "23456789",
  symbols: "!@#$%^&*_-+=",
} as const;

export type CharacterSet = keyof typeof CHARACTER_SETS;

/** Every set: the default. */
export const CHARSET = Object.values(CHARACTER_SETS).join("");

/** 24 characters: ~140 bits of entropy at the full charset's size. */
export const GENERATED_VALUE_LENGTH = 24;
export const MIN_LENGTH = 8;
export const MAX_LENGTH = 128;
export const DEFAULT_WORDS = 6;
export const MIN_WORDS = 4;
export const MAX_WORDS = 12;
export const SEPARATORS = ["-", " ", ".", "_"] as const;

export interface CharacterOptions {
  kind: "characters";
  length: number;
  sets: CharacterSet[];
}

export interface PassphraseOptions {
  kind: "passphrase";
  words: number;
  separator: (typeof SEPARATORS)[number];
  capitalize: boolean;
}

export type GeneratorOptions = CharacterOptions | PassphraseOptions;

export const DEFAULT_CHARACTERS: CharacterOptions = {
  kind: "characters",
  length: GENERATED_VALUE_LENGTH,
  sets: ["uppercase", "lowercase", "digits", "symbols"],
};

export const DEFAULT_PASSPHRASE: PassphraseOptions = {
  kind: "passphrase",
  words: DEFAULT_WORDS,
  separator: "-",
  capitalize: false,
};

/** A uniform integer in [0, n), for n up to 2^32. */
export function randomIndex(n: number): number {
  if (!Number.isInteger(n) || n <= 0 || n > 2 ** 32) throw new RangeError(`bad range ${n}`);
  // Values at or above this bound would bias the modulo; reject them.
  const bound = 2 ** 32 - (2 ** 32 % n);
  const buf = new Uint32Array(1);
  for (;;) {
    crypto.getRandomValues(buf);
    const v = buf[0] ?? 0;
    if (v < bound) return v % n;
  }
}

function clamp(n: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, Math.round(Number.isFinite(n) ? n : min)));
}

/**
 * Characters from the chosen sets, with at least one from each (sites
 * that demand "a digit and a symbol" accept it). Drawing whole values and
 * keeping the first that qualifies keeps every qualifying value equally
 * likely.
 */
export function generateCharacters(options: Omit<CharacterOptions, "kind">): string {
  const sets = [...new Set(options.sets)].filter((s) => s in CHARACTER_SETS);
  if (sets.length === 0) throw new RangeError("pick at least one character set");
  const length = clamp(options.length, Math.max(sets.length, 1), MAX_LENGTH);
  const charset = sets.map((s) => CHARACTER_SETS[s]).join("");
  for (;;) {
    let value = "";
    for (let i = 0; i < length; i++) value += charset.charAt(randomIndex(charset.length));
    if (sets.every((s) => [...CHARACTER_SETS[s]].some((c) => value.includes(c)))) return value;
  }
}

/** The default: every set, 24 characters. */
export function generateSecretValue(length: number = GENERATED_VALUE_LENGTH): string {
  if (length <= 0) return "";
  return generateCharacters({ length, sets: DEFAULT_CHARACTERS.sets });
}

/** Words drawn independently and uniformly from `wordlist`. */
export function generatePassphrase(
  options: Omit<PassphraseOptions, "kind">,
  wordlist: readonly string[],
): string {
  if (wordlist.length < 2) throw new RangeError("the wordlist is empty");
  const words = clamp(options.words, MIN_WORDS, MAX_WORDS);
  return Array.from({ length: words }, () => {
    const word = wordlist[randomIndex(wordlist.length)] ?? "";
    return options.capitalize ? word.charAt(0).toUpperCase() + word.slice(1) : word;
  }).join(options.separator);
}

/**
 * How hard the value is to guess, in bits, from how it was made (not from
 * the value itself). Capitalizing every word adds nothing.
 */
export function entropyBits(options: GeneratorOptions, wordlistSize = 7776): number {
  if (options.kind === "passphrase") {
    return Math.floor(clamp(options.words, MIN_WORDS, MAX_WORDS) * Math.log2(wordlistSize));
  }
  const size = [...new Set(options.sets)].reduce((n, s) => n + CHARACTER_SETS[s].length, 0);
  return size === 0 ? 0 : Math.floor(clamp(options.length, 1, MAX_LENGTH) * Math.log2(size));
}

let wordlist: Promise<readonly string[]> | null = null;

/** The EFF list, fetched once when passphrase mode is first used. */
export function loadWordlist(): Promise<readonly string[]> {
  wordlist ??= import("./wordlist").then((m) => m.EFF_LARGE_WORDLIST);
  return wordlist;
}
