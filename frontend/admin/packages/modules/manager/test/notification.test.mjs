import assert from "node:assert/strict";
import test from "node:test";
import { resolveEducationNotification } from "../src/api/manager/notification.ts";

test("教师通知保留长编号，申请必须包含来源班级", () => {
  const id = "9223372036854775807";
  const params = { target_kind: "classroom_application", target_id: id, classroom_id: "88" };
  assert.deepEqual(resolveEducationNotification(JSON.stringify(params)), {
    name: "ClassroomApplications",
    query: { classroom_id: "88", application_id: id }
  });
  assert.deepEqual(resolveEducationNotification(JSON.stringify({ target_kind: "answer_attempt", target_id: id })), {
    name: "AnswerGrading",
    query: { attempt_id: id }
  });
});

test("拒绝异常参数、过大编号、未知目标及缺少班级的申请", () => {
  for (const input of [
    "{",
    "null",
    '{"target_kind":"answer_attempt","target_id":"9223372036854775808"}',
    '{"target_kind":"answer_attempt","target_id":11}',
    '{"target_kind":"classroom_application","target_id":"1"}',
    '{"target_kind":"Profile","target_id":"1"}',
    '{"target_kind":"answer_attempt","target_id":"1/2"}'
  ]) assert.equal(resolveEducationNotification(input), undefined);
});
