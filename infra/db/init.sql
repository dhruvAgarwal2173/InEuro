-- LOCAL DEVELOPMENT ONLY. Creates the two service logins with throwaway passwords.
-- In any hosted environment, create these logins with real secrets outside version control.
CREATE ROLE role_api NOLOGIN;
CREATE ROLE role_ingest NOLOGIN;
CREATE ROLE api_user LOGIN PASSWORD 'dev_api' IN ROLE role_api;
CREATE ROLE ingest_user LOGIN PASSWORD 'dev_ingest' IN ROLE role_ingest;
