// PoC schema: collections, $jsonSchema validators and indexes.
// Applied with the administrator account (see SPIKE.md, "Commandes pour tester").
// Can be run again: an existing collection gets its validator replaced
// (collMod), and creating an index that already exists does nothing.

const nodeSchema = (type) => ({
  bsonType: "object",
  required: ["id", "type", "service", "name", "params"],
  properties: {
    id: { bsonType: "string" },
    type: { enum: [type] },
    service: { bsonType: "string" },
    name: { bsonType: "string" },
    params: { bsonType: "object" },
  },
});

const collections = [
  {
    name: "users",
    schema: {
      bsonType: "object",
      required: ["email", "created_at"],
      properties: {
        email: { bsonType: "string", minLength: 3, maxLength: 254 },
        display_name: { bsonType: "string" },
        created_at: { bsonType: "date" },
      },
    },
    indexes: [{ key: { email: 1 }, name: "users_email_unique", unique: true }],
  },
  {
    name: "workflows",
    schema: {
      bsonType: "object",
      required: ["owner_id", "name", "enabled", "nodes", "created_at"],
      properties: {
        owner_id: { bsonType: "objectId" },
        name: { bsonType: "string", minLength: 1 },
        enabled: { bsonType: "bool" },
        created_at: { bsonType: "date" },
        // The first node is the trigger (items), every following one is a
        // reaction (additionalItems). No maxItems: 4 is not a maximum.
        nodes: {
          bsonType: "array",
          minItems: 2,
          items: [nodeSchema("trigger")],
          additionalItems: nodeSchema("reaction"),
        },
      },
    },
    indexes: [{ key: { owner_id: 1 }, name: "workflows_owner_id" }],
  },
  {
    name: "events",
    schema: {
      bsonType: "object",
      required: ["service", "external_id", "received_at"],
      properties: {
        service: { bsonType: "string", minLength: 1 },
        external_id: { bsonType: "string", minLength: 1 },
        received_at: { bsonType: "date" },
        payload: { bsonType: "object" },
      },
    },
    // Hook deduplication: the database refuses a second identical occurrence.
    indexes: [
      {
        key: { service: 1, external_id: 1 },
        name: "events_service_external_id_unique",
        unique: true,
      },
    ],
  },
];

function applyCollection({ name, schema, indexes }) {
  const options = {
    validator: { $jsonSchema: schema },
    validationLevel: "strict",
    validationAction: "error",
  };
  const exists = db.getCollectionNames().includes(name);
  if (exists) {
    db.runCommand({ collMod: name, ...options });
  } else {
    db.createCollection(name, options);
  }
  db.runCommand({ createIndexes: name, indexes });
  print(`${exists ? "mis à jour" : "créé"}  ${name}`);
}

collections.forEach(applyCollection);
