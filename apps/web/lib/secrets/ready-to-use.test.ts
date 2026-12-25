import { describe, expect, it } from "vitest";
import { connectionString, fileName, keyFile, sshCommand, websiteHref } from "./ready-to-use";

describe("websiteHref", () => {
  it.each([
    ["https://aws.amazon.com/login", "https://aws.amazon.com/login"],
    ["http://10.0.0.1:8080", "http://10.0.0.1:8080/"],
    ["github.com/login", "https://github.com/login"],
    ["localhost", null],
    ["javascript:alert(1)", null],
    ["javascript://example.com/%0aalert(1)", null],
    ["ask Mira", null],
    ["", null],
    [undefined, null],
  ])("%s", (raw, href) => expect(websiteHref(raw)).toBe(href));
});

describe("connectionString", () => {
  const db = { host: "db.internal", port: "5432", database: "app", username: "app" };
  it("puts the parts together, and escapes what an address can't hold", () => {
    expect(connectionString({ ...db, sslMode: "require" }, "p@ss/w:rd")).toBe(
      "postgresql://app:p%40ss%2Fw%3Ard@db.internal:5432/app?sslmode=require",
    );
    expect(connectionString({ ...db, port: "3306", sslMode: "REQUIRED" }, "pw")).toBe(
      "mysql://app:pw@db.internal:3306/app?ssl-mode=REQUIRED",
    );
    expect(connectionString({ host: "cache:6379" }, "pw")).toBe("redis://:pw@cache:6379");
    expect(connectionString({ ...db, host: "::1" }, "pw")).toBe(
      "postgresql://app:pw@[::1]:5432/app",
    );
  });
  it("tells PostgreSQL by its SSL mode when there's no port", () => {
    expect(connectionString({ host: "db", sslMode: "verify-full" }, "pw")).toBe(
      "postgresql://:pw@db/?sslmode=verify-full",
    );
  });
  it("gives none rather than a wrong one", () => {
    expect(connectionString({ host: "db" }, "pw")).toBeNull();
    expect(connectionString({ ...db, port: "9999" }, "pw")).toBeNull();
    expect(connectionString({ ...db, port: "27017", sslMode: "require" }, "pw")).toBeNull();
    expect(connectionString({ ...db, host: "evil@db" }, "pw")).toBeNull();
  });
});

describe("sshCommand", () => {
  it("names the user, the host and an odd port", () => {
    expect(sshCommand({ host: "10.0.0.1", username: "ubuntu" })).toBe("ssh ubuntu@10.0.0.1");
    expect(sshCommand({ host: "bastion.example.com:2222" })).toBe(
      "ssh -p 2222 bastion.example.com",
    );
  });
  it("lets nothing through that a shell or ssh would act on", () => {
    expect(sshCommand({ host: "h; rm -rf ~" })).toBeNull();
    expect(sshCommand({ host: "-oProxyCommand=x" })).toBeNull();
    expect(sshCommand({ host: "h", username: "$(id)" })).toBeNull();
    expect(sshCommand({ host: "h", username: "-oProxyCommand=x" })).toBeNull();
    expect(sshCommand({ username: "ubuntu" })).toBeNull();
  });
});

it("names files plainly", () => {
  expect(fileName("Checkout service .env", "env")).toBe("checkout-service.env");
  expect(fileName("../../etc", "key")).toBe("etc.key");
  expect(fileName("金庫", "key")).toBe("secret.key");
});

it("ends a key the way ssh wants it", () => {
  expect(keyFile("-----BEGIN\r\nabc\r\n-----END")).toBe("-----BEGIN\nabc\n-----END\n");
});
