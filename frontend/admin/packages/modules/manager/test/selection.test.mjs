import assert from "node:assert/strict";
import test from "node:test";
import { selectionId } from "../src/views/selection.ts";

test("下拉入口保留有效的长字符串编号", () => {
  for (const id of ["1", "9007199254740993", "9223372036854775807"]) assert.equal(selectionId(id), id);
});

test("下拉入口忽略未选中、无效和重复的链接参数", () => {
  for (const value of [undefined, null, "", "0", "01", "-1", " 1", "1.0", "9223372036854775808", 1, ["1", "2"]]) {
    assert.equal(selectionId(value), undefined);
  }
});
