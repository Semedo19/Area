-- Schéma du PoC de l'ADR 0013 : le strict nécessaire pour exécuter un run nœud par nœud, le faire échouer, le
-- réessayer et le rejouer. Pas de trigger ni de condition : un run est une chaîne de réactions.

-- Une Subscription par compte relié. provider_revoked simule le fournisseur : quand il vaut true, le fournisseur
-- refuse le jeton (invalid_grant), comme si l'utilisateur avait retiré l'accès.
CREATE TABLE subscriptions (
    id               int         PRIMARY KEY,
    state            text        NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'to_reconnect')),
    provider_revoked boolean     NOT NULL DEFAULT false,
    reconnected_at   timestamptz
);
INSERT INTO subscriptions (id) VALUES (1), (2);

-- paused_items : réglage de la pause de l'ADR 0010 (traiter ou ignorer à la reconnexion).
CREATE TABLE workflows (
    id           bigserial PRIMARY KEY,
    active       boolean   NOT NULL DEFAULT true,
    paused_items text      NOT NULL DEFAULT 'process' CHECK (paused_items IN ('process', 'ignore'))
);

-- Un nœud garde son identifiant quand le workflow est modifié (ADR 0007).
CREATE TABLE nodes (
    workflow_id     bigint NOT NULL REFERENCES workflows ON DELETE CASCADE,
    id              text   NOT NULL,
    position        int    NOT NULL,
    subscription_id int    NOT NULL REFERENCES subscriptions,
    params          jsonb  NOT NULL,
    PRIMARY KEY (workflow_id, id),
    UNIQUE (workflow_id, position)
);

-- Statuts d'un run : ADR 0013, section « Statuts ». job_id : la tâche River en cours, pour retrouver un run
-- dont la tâche a disparu (cmd/cli sweep).
CREATE TABLE runs (
    id          bigserial   PRIMARY KEY,
    workflow_id bigint      NOT NULL REFERENCES workflows,
    status      text        NOT NULL CHECK (status IN
                    ('queued', 'running', 'retrying', 'succeeded', 'failed', 'held', 'ignored')),
    job_id      bigint,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- Une étape par nœud du chemin. input : les paramètres réellement envoyés, après substitution des key paths.
CREATE TABLE steps (
    run_id        bigint      NOT NULL REFERENCES runs ON DELETE CASCADE,
    node_id       text        NOT NULL,
    status        text        NOT NULL CHECK (status IN ('succeeded', 'failed', 'skipped')),
    attempts      int         NOT NULL DEFAULT 0,
    input         jsonb,
    output        jsonb,
    error_code    text,
    error_message text,
    PRIMARY KEY (run_id, node_id)
);

-- Journal de chaque appel au connecteur, pour mesurer les essais et les délais entre eux.
CREATE TABLE attempts (
    run_id  bigint      NOT NULL,
    node_id text        NOT NULL,
    at      timestamptz NOT NULL DEFAULT clock_timestamp(),
    result  text        NOT NULL
);

-- Le faux service extérieur : ce qu'il a réellement fait (un message posté), et les pannes programmées par le
-- scénario. Chaque appel consomme le premier élément de outcomes ; liste vide = tout va bien.
CREATE TABLE fake_effects (
    run_id  bigint      NOT NULL,
    node_id text        NOT NULL,
    channel text        NOT NULL,
    at      timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE fake_script (
    node_id  text   PRIMARY KEY,
    outcomes text[] NOT NULL
);

-- Crée un workflow de trois réactions et rend son identifiant :
--   r1 : poste « nouvelle issue » (Subscription 2, jamais refusée) et publie message_id ;
--   r2 : poste un lien vers le message de r1, dans r2_channel (Subscription 1) ;
--   r3 : poste « fin » (Subscription 1).
-- Le salon « deleted » n'existe pas : le faux service répond 404.
CREATE FUNCTION poc_new_workflow(r2_channel text DEFAULT 'general', paused text DEFAULT 'process')
RETURNS bigint LANGUAGE plpgsql AS $$
DECLARE
    wf bigint;
BEGIN
    INSERT INTO workflows (paused_items) VALUES (paused) RETURNING id INTO wf;
    INSERT INTO nodes VALUES
        (wf, 'r1', 1, 2, '{"channel": "general", "text": "nouvelle issue"}'),
        (wf, 'r2', 2, 1, jsonb_build_object('channel', r2_channel, 'text', 'suite de {{ r1.message_id }}')),
        (wf, 'r3', 3, 1, '{"channel": "general", "text": "fin"}');
    RETURN wf;
END $$;
