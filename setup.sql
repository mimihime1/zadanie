\set ON_ERROR_STOP on
\getenv pw WORKSHOP_PASSWORD
CREATE ROLE workshop_owner NOLOGIN;
CREATE ROLE workshop_api LOGIN PASSWORD :'pw';
CREATE DATABASE workshop OWNER workshop_owner;
\connect workshop
SET ROLE workshop_owner;
REVOKE ALL ON DATABASE workshop FROM PUBLIC;
GRANT CONNECT ON DATABASE workshop TO workshop_api;
\ir migrate.sql
