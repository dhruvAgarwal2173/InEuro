-- Neon (or any managed PostgreSQL): the two service logins.
--
-- infra/db/init.sql does this for the local Docker database, with throwaway passwords, and only
-- because Docker runs it when the database is first made. A managed database never runs that
-- file, and Neon refuses weak passwords such as "dev_api". Run THIS instead, once, as the
-- database owner on the DIRECT host (not the -pooler one), AFTER the migrations
-- (migration 0001 creates the two group roles, role_api and role_ingest).
--
-- The command is in docs/DEPLOY.md, "Later: Fly.io + Neon", step 3: it makes the two passwords
-- first and keeps them in shell variables (letters and digits only, so they can go into a
-- database address unchanged), then passes them here as api_password and ingest_password.
-- psql prints nothing secret. Neon wants the password in plain text in the statement and at
-- least 12 mixed characters.
CREATE ROLE api_user LOGIN PASSWORD :'api_password' IN ROLE role_api;
CREATE ROLE ingest_user LOGIN PASSWORD :'ingest_password' IN ROLE role_ingest;
