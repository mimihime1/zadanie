CREATE INDEX sessions_expiry ON sessions(expires);
CREATE INDEX tickets_closed ON tickets(closed) WHERE status IN ('sold','issued');
CREATE INDEX tickets_client ON tickets(client);
