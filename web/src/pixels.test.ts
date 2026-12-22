import { describe, expect, test } from "vitest";
import { CAT_POSES } from "./pixels";

describe("sprites do gato", () => {
  test("todo quadro tem 16x13", () => {
    for (const map of Object.values(CAT_POSES).flat()) {
      expect(map).toHaveLength(13);
      expect(map.map((row) => row.length)).toEqual(Array(13).fill(16));
    }
  });
});
