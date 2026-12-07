-- Cas de test du schéma (schema.sql). Le script s'arrête en erreur si un cas ne se comporte pas comme annoncé.

-- Exécute une insertion qui doit être refusée par la base, et affiche la contrainte qui la refuse.
CREATE FUNCTION refused(label TEXT, stmt TEXT) RETURNS TEXT LANGUAGE plpgsql AS $$
DECLARE c TEXT;
BEGIN
  BEGIN
    EXECUTE stmt;
  EXCEPTION WHEN check_violation OR unique_violation THEN
    GET STACKED DIAGNOSTICS c = CONSTRAINT_NAME;
    RETURN 'refusé par la base       ' || label || ' (' || c || ')';
  END;
  RAISE EXCEPTION 'accepté à tort : %', label;
END $$;

-- Exécute une insertion que la base laisse passer, puis l'annule : la règle revient au serveur.
CREATE FUNCTION server_rule(label TEXT, stmt TEXT) RETURNS TEXT LANGUAGE plpgsql AS $$
BEGIN
  BEGIN
    EXECUTE stmt;
    RAISE EXCEPTION USING ERRCODE = 'P0099';
  EXCEPTION WHEN SQLSTATE 'P0099' THEN
    RETURN 'accepté par la base      ' || label || ' : à refuser par le serveur';
  END;
END $$;

INSERT INTO workflow (id, name) OVERRIDING SYSTEM VALUE VALUES
  (1, 'MVP : issue, condition, deux branches'),
  (2, 'Démo : quatre réactions sans condition'),
  (3, 'Filtre : branche sinon vide'),
  (4, 'AREA : une seule réaction'),
  (5, 'Vide');

\echo '== Workflows valides, acceptés'
INSERT INTO workflow_node VALUES
  (1, 'trigger', 'trigger',   'main', 0, 'github.issue_opened',  '{"repo": "equipe/area"}'),
  (1, 'node_1',  'condition', 'main', 1, NULL, '{"left": "{{ trigger.labels }}", "operator": "contains", "right": "bug"}'),
  (1, 'node_2',  'reaction',  'then', 0, 'discord.send_message', '{}'),
  (1, 'node_3',  'reaction',  'then', 1, 'github.comment_issue', '{}'),
  (1, 'node_4',  'reaction',  'else', 0, 'github.comment_issue', '{}'),
  (2, 'trigger', 'trigger',   'main', 0, 'gmail.email_received', '{}'),
  (2, 'node_1',  'reaction',  'main', 1, 'github.create_issue',  '{}'),
  (2, 'node_2',  'reaction',  'main', 2, 'discord.send_message', '{}'),
  (2, 'node_3',  'reaction',  'main', 3, 'calendar.create_event', '{}'),
  (2, 'node_4',  'reaction',  'main', 4, 'gmail.send_email',     '{}'),
  (3, 'trigger', 'trigger',   'main', 0, 'github.issue_opened',  '{}'),
  (3, 'node_1',  'condition', 'main', 1, NULL, '{}'),
  (3, 'node_2',  'reaction',  'then', 0, 'discord.send_message', '{}'),
  (4, 'trigger', 'trigger',   'main', 0, 'spotify.track_saved',  '{}'),
  (4, 'node_1',  'reaction',  'main', 1, 'spotify.add_to_playlist', '{}');
SELECT w.name, count(n.node_id) AS noeuds FROM workflow w JOIN workflow_node n ON n.workflow_id = w.id
GROUP BY w.id, w.name ORDER BY w.id;

\pset tuples_only on
\pset format unaligned
\echo '== Formes interdites'
SELECT refused('second trigger',
  $$INSERT INTO workflow_node VALUES (2, 'node_9', 'trigger', 'main', 5, 'github.issue_opened', '{}')$$);
SELECT refused('trigger ailleurs qu''en tête',
  $$INSERT INTO workflow_node VALUES (5, 'trigger', 'trigger', 'main', 1, 'github.issue_opened', '{}')$$);
SELECT refused('réaction à la place du trigger',
  $$INSERT INTO workflow_node VALUES (5, 'node_1', 'reaction', 'main', 0, 'github.create_issue', '{}')$$);
SELECT refused('seconde condition',
  $$INSERT INTO workflow_node VALUES (1, 'node_5', 'condition', 'main', 2, NULL, '{}')$$);
SELECT refused('condition dans une branche',
  $$INSERT INTO workflow_node VALUES (2, 'node_5', 'condition', 'then', 0, NULL, '{}')$$);
SELECT refused('condition avec un type du catalogue',
  $$INSERT INTO workflow_node VALUES (2, 'node_5', 'condition', 'main', 5, 'github.create_issue', '{}')$$);
SELECT refused('réaction sans type',
  $$INSERT INTO workflow_node VALUES (2, 'node_5', 'reaction', 'main', 5, NULL, '{}')$$);
SELECT refused('deux nœuds à la même place',
  $$INSERT INTO workflow_node VALUES (1, 'node_5', 'reaction', 'then', 1, 'github.create_issue', '{}')$$);
SELECT refused('identifiant mal formé',
  $$INSERT INTO workflow_node VALUES (1, 'node_0', 'reaction', 'then', 2, 'github.create_issue', '{}')$$);
SELECT refused('identifiant déjà pris',
  $$INSERT INTO workflow_node VALUES (1, 'node_2', 'reaction', 'then', 2, 'github.create_issue', '{}')$$);

\echo '== Règles qui restent au serveur'
SELECT server_rule('réaction après la condition, sur la chaîne principale',
  $$INSERT INTO workflow_node VALUES (1, 'node_5', 'reaction', 'main', 2, 'github.create_issue', '{}')$$);
SELECT server_rule('branche sans condition',
  $$INSERT INTO workflow_node VALUES (2, 'node_5', 'reaction', 'then', 0, 'github.create_issue', '{}')$$);
SELECT server_rule('trou dans les positions',
  $$INSERT INTO workflow_node VALUES (2, 'node_5', 'reaction', 'main', 9, 'github.create_issue', '{}')$$);

\pset tuples_only off
\pset format aligned
\echo '== Supprimer un workflow supprime ses nœuds'
DELETE FROM workflow WHERE id = 1;
SELECT count(*) AS noeuds_restants_du_workflow_1 FROM workflow_node WHERE workflow_id = 1;

\echo '== Lecture de la définition entière, dans l''ordre d''exécution'
SELECT node_id, kind, branch, position, type FROM workflow_node WHERE workflow_id = 3
ORDER BY CASE branch WHEN 'main' THEN 0 WHEN 'then' THEN 1 ELSE 2 END, position;
