import { expect, test } from "vitest";
import { entryTarget } from "./entry";

test.each([
  { search: "", expected: { action: "list" } },
  { search: "?view=expenses&view=recent", expected: { action: "list" } },
  {
    search: "?event=trip%2F2026+June&view=expenses",
    expected: { action: "open", eventId: "trip/2026 June" },
  },
  {
    search: "?draft=receipt%2B%252F&%65vent=trip",
    expected: { action: "draft", eventId: "trip", draftId: "receipt+%2F" },
  },
  {
    search: "?event=trip&expense=%31",
    expected: { action: "draft", eventId: "trip", number: 1 },
  },
  {
    search: "?event=trip&expense=9007199254740991",
    expected: { action: "draft", eventId: "trip", number: 9007199254740991 },
  },
])("resolves '$search'", ({ search, expected }) => {
  expect(entryTarget(search)).toStrictEqual(expected);
});

test.each([
  "?event=trip&event=trip",
  "?event=trip&%65vent=other",
  "?event=trip&draft=receipt&draft=receipt",
  "?event=trip&expense=1&expense=1",
  "?event=",
  "?event=&draft=receipt",
  "?event=&expense=1",
  "?event=trip&draft=",
  "?event=trip&expense=",
  "?draft=receipt",
  "?expense=1",
  "?event=trip&draft=receipt&expense=1",
])("rejects '%s'", (search) => {
  expect(entryTarget(search)).toStrictEqual({ action: "invalid" });
});

test.each([
  "0",
  "01",
  "-1",
  "%2B1",
  "+1",
  "1%0A",
  "1.0",
  "1e2",
  "0x10",
  "%EF%BC%91",
  "9007199254740992",
])("rejects noncanonical or unsafe expense '%s'", (expense) => {
  expect(entryTarget(`?event=trip&expense=${expense}`)).toStrictEqual({
    action: "invalid",
  });
});
