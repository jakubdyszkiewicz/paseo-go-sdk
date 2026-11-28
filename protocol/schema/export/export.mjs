// Exports every message of the Paseo daemon protocol as an OpenAPI 3.0
// document, from the Zod schemas published in @getpaseo/protocol. oapi-codegen
// turns the document into Go types (see ../../generate.go).
//
// The messages are the members of Paseo's WebSocket and session message
// unions. Every schema Paseo exports under a name (FooSchema) that a message
// uses becomes a component named after it (Foo), so the Go types carry
// Paseo's names; schemas without a name are inlined where they are used.
//
// Usage: node export.mjs OUTPUT.json
import fs from "node:fs";
import * as M from "@getpaseo/protocol/messages";
import { z } from "zod";

const output = process.argv[2];
if (!output) {
  console.error("usage: node export.mjs OUTPUT.json");
  process.exit(2);
}

// Paseo exports its schemas from many modules; the package's exports map makes
// each module under dist/ importable. Name every exported schema after its
// export, skipping the generated validators.
const dist = new URL("./node_modules/@getpaseo/protocol/dist/", import.meta.url);
const modules = fs
  .readdirSync(dist, { recursive: true })
  .filter((file) => file.endsWith(".js") && !file.startsWith("generated/"))
  .sort();
const names = new Map(); // schema -> name
const schemasByName = new Map(); // name -> schema
for (const file of modules) {
  const exports = await import(`@getpaseo/protocol/${file.slice(0, -".js".length)}`);
  for (const [exportName, schema] of Object.entries(exports)) {
    if (!exportName.endsWith("Schema") || !schema?._zod) continue;
    const name = exportName.slice(0, -"Schema".length);
    const known = schemasByName.get(name);
    if (known && known !== schema) throw new Error(`@getpaseo/protocol exports two different ${exportName}s`);
    // A schema exported under several names keeps the first in module order.
    if (!names.has(schema)) names.set(schema, name);
    schemasByName.set(name, schema);
  }
}

// The messages are the members of the WebSocket unions, with the session
// envelopes replaced by the members of the session unions they carry.
const envelopes = new Set([M.WSSessionInboundSchema, M.WSSessionOutboundSchema]);
const members = [
  ...M.WSInboundMessageSchema._zod.def.options,
  ...M.WSOutboundMessageSchema._zod.def.options,
  ...M.SessionInboundMessageSchema._zod.def.options,
  ...M.SessionOutboundMessageSchema._zod.def.options,
].filter((schema) => !envelopes.has(schema));
const messages = [...new Set(members)].map((schema) => {
  const name = names.get(schema);
  if (!name) throw new Error(`@getpaseo/protocol does not export the schema of ${JSON.stringify(schema._zod.def.shape?.type?._zod.def.values)}`);
  return name;
});

// The wire format is what the receiving side parses, which is each schema's
// Zod input: fields with defaults are optional and transforms do not apply.
const registry = z.registry();
for (const [schema, name] of names) registry.add(schema, { id: name });
const exported = z.toJSONSchema(registry, {
  target: "openapi-3.0",
  unrepresentable: "any",
  io: "input",
  uri: (id) => `#/components/schemas/${id}`,
});
// Keep the messages and the named schemas they use. The status message leaves
// its payload open, so keep the *StatusPayload schemas it carries as well.
const roots = [...messages, ...[...schemasByName.keys()].filter((name) => name.endsWith("StatusPayload"))];
const reachable = new Set();
const visit = (name) => {
  if (reachable.has(name)) return;
  reachable.add(name);
  JSON.stringify(exported.schemas[name], (key, value) => {
    if (key === "$ref" && typeof value === "string") visit(value.slice("#/components/schemas/".length));
    return value;
  });
};
roots.forEach(visit);
// The package's exports map hides package.json, so read it from disk.
const manifest = new URL("./node_modules/@getpaseo/protocol/package.json", import.meta.url);
const { version } = JSON.parse(fs.readFileSync(manifest, "utf8"));
const schemas = {};
for (const name of [...reachable].sort()) {
  schemas[name] = JSON.parse(JSON.stringify(exported.schemas[name], (key, value) => (key === "$id" || key === "$schema" || key === "id" && typeof value === "string" && value === name ? undefined : value)));
}
// Go type names for schemas whose generated names would collide, keyed by
// schema name and property path.
const goTypeNames = {
  // checks[].status and checksStatus both become ...PullRequestChecksStatus.
  "WorkspaceGitHubRuntimePayload.pullRequest.checksStatus": "WorkspaceGitHubRuntimePayloadPullRequestChecksSummaryStatus",
};
for (const [path, typeName] of Object.entries(goTypeNames)) {
  const [schemaName, ...properties] = path.split(".");
  let node = schemas[schemaName];
  for (const property of properties) {
    // Optional properties may be wrapped in a nullable anyOf.
    const object = node?.properties ? node : node?.anyOf?.find((variant) => variant.properties);
    node = object?.properties?.[property];
  }
  if (!node) throw new Error(`goTypeNames: ${path} not found`);
  node["x-go-type-name"] = typeName;
}
const document = {
  openapi: "3.0.3",
  info: {
    title: "Paseo daemon protocol",
    description: "Generated by protocol/schema/export from @getpaseo/protocol. Do not edit.",
    version,
  },
  paths: {},
  components: { schemas },
};
fs.writeFileSync(output, JSON.stringify(document, null, 2) + "\n");
console.log(`Exported ${messages.length} messages and ${Object.keys(schemas).length - messages.length} shared schemas from @getpaseo/protocol ${version} to ${output}`);
