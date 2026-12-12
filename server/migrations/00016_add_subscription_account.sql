-- +goose Up

-- The account that a Subscription links, for a service that records one: the
-- Discord server where the user added the bot of the application (ADR 0019).
-- The connectors read it from the answer of the link, never from the user,
-- and give it to the nodes (node.Call.Account). NULL for the other services.
-- Like the tokens, it stays closed to the API and the scheduler: the column
-- grants of 00010 do not name it, and the connectors reach it through their
-- rights on the whole table.
ALTER TABLE subscription
  ADD COLUMN account text CHECK (account <> '');
