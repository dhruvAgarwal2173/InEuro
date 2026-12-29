import { expect, test } from "bun:test";
import { plainLabel } from "./plainLabel";

test("tariff wording is said plainly", () => {
  expect(plainLabel("Of cotton")).toBe("Made of cotton");
  expect(plainLabel("Of other textile materials")).toBe("Made of another fabric, such as polyester or a blend");
  expect(plainLabel("Other: Of other textile materials")).toBe("Made of another fabric, such as polyester or a blend");
  expect(plainLabel("Other: Of cotton")).toBe("Made of cotton");
  expect(plainLabel("Of other materials")).toBe("Made of another material");
  expect(plainLabel("Other", ["Of cotton", "Other"])).toBe("Any other kind (not cotton)");
  expect(plainLabel("Of other", ["Of cotton", "Of wool", "Of other"])).toBe("Any other kind (not cotton or wool)");
  expect(plainLabel("Other: Other")).toBe("Any other kind");
  expect(plainLabel("Others")).toBe("Any other kind");
  expect(plainLabel("Other machinery")).toBe("Other machinery");
  expect(plainLabel("Television cameras")).toBe("Television cameras");
});
