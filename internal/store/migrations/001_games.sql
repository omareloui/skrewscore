-- Each game is one JSON document (game.Game), replaced whole on every save.
CREATE TABLE games (
  id         TEXT PRIMARY KEY,
  created_at TEXT NOT NULL,
  data       TEXT NOT NULL
) STRICT;

CREATE INDEX games_created_at ON games (created_at);
