import { expect, it } from "vitest";
import { scheduleText } from "./schedule";

it.each([
  ["0 2 * * *", "every day at 02:00 UTC"],
  ["30 14 * * *", "every day at 14:30 UTC"],
  ["* * * * *", "every minute"],
  ["*/5 * * * *", "every 5 minutes"],
  ["0 * * * *", "every hour"],
  ["15 * * * *", "every hour at :15"],
  ["0 2 * * 1", "0 2 * * 1"],
  ["0 2,14 * * *", "0 2,14 * * *"],
  ["@daily", "@daily"],
])("%s is %s", (spec, words) => {
  expect(scheduleText(spec)).toBe(words);
});
