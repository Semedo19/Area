// Runs once, by the image entrypoint, on the first start with an empty volume.
// It creates the application account only: the schema lives in schema.js.
// Credentials come from the container environment, never from this file.

function requireEnv(name) {
  const value = process.env[name];
  if (!value) {
    throw new Error(`missing environment variable ${name}`);
  }
  return value;
}

const dbName = requireEnv("MONGO_INITDB_DATABASE");

// readWrite on the application database only: no access to other databases,
// no user management, no validator change (collMod is not part of readWrite).
db.getSiblingDB(dbName).createUser({
  user: requireEnv("APP_USERNAME"),
  pwd: requireEnv("APP_PASSWORD"),
  roles: [{ role: "readWrite", db: dbName }],
});

print(`application account created for database ${dbName}`);
