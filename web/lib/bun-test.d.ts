// Just enough of bun's own test runner for `tsc` to pass. No package is installed for it.
declare module "bun:test" {
  export function describe(name: string, body: () => void): void;
  export function test(name: string, body: () => void | Promise<void>): void;
  interface Matchers {
    not: Matchers;
    toBe(expected: unknown): void;
    toEqual(expected: unknown): void;
    toBeNull(): void;
    toBeUndefined(): void;
    toContain(expected: unknown): void;
    toHaveLength(expected: number): void;
    toBeGreaterThan(expected: number): void;
    toMatch(expected: RegExp | string): void;
    toMatchObject(expected: object): void;
  }
  export function expect(value: unknown): Matchers;
}
interface ImportMeta {
  dir: string;
}
