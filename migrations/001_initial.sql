CREATE TABLE staff(
 id serial primary key, email text unique not null, hash text not null,
 owner boolean not null default false);
CREATE UNIQUE INDEX one_owner ON staff(owner) WHERE owner;
CREATE TABLE sessions(
 digest text primary key, employee int not null references staff,
 expires timestamptz not null default now()+interval '24 hours');
CREATE TABLE clients(
 id serial primary key,name text not null check(trim(name)<>''),phone text unique not null check(trim(phone)<>''));
CREATE TABLE products(
 id serial primary key,sku text unique not null check(trim(sku)<>''),name text not null check(trim(name)<>''),
 price bigint not null check(price between 0 and 1000000000));
CREATE TABLE tickets(
 id serial primary key, employee int not null references staff, created timestamptz not null default now(),
 client int references clients,device text,problem text,assignee int references staff,
 status text not null default 'new' check(status in ('new','repair','ready','issued','cancelled','sold')),
 closed timestamptz,
 check((status in ('issued','cancelled','sold'))=(closed is not null)),
 check((status='sold' and device is null and problem is null and assignee is null)
 or (status<>'sold' and client is not null and device is not null and trim(device)<>'' and problem is not null and trim(problem)<>'')));
CREATE TABLE jobs(
 id serial primary key,ticket int not null references tickets,name text not null check(trim(name)<>''),
 price bigint not null check(price between 0 and 1000000000));
CREATE TABLE movements(
 id serial primary key, product int not null references products,employee int not null references staff,
 created timestamptz not null default now(),ticket int references tickets,
 quantity int not null check(quantity between -100000 and 100000 and quantity<>0),
 price bigint not null check(price between 0 and 1000000000),
 check((ticket is null)=(quantity>0)));
CREATE INDEX ON movements(product);
CREATE INDEX ON movements(ticket);
CREATE INDEX ON jobs(ticket);
CREATE VIEW inventory AS
 SELECT p.*,coalesce(sum(m.quantity) filter(where t.status is distinct from 'cancelled'),0) as stock
 FROM products p left join movements m on m.product=p.id left join tickets t on t.id=m.ticket group by p.id;
CREATE VIEW totals AS
 SELECT t.*,coalesce((select sum(price) from jobs where ticket=t.id),0)
 +coalesce((select sum(-quantity*price) from movements where ticket=t.id),0) as total from tickets t;
GRANT SELECT,INSERT ON staff,sessions,clients,tickets,jobs,products,movements TO workshop_api;
GRANT SELECT ON inventory,totals TO workshop_api;
GRANT UPDATE(status,closed,assignee) ON tickets TO workshop_api;
GRANT UPDATE(price) ON products TO workshop_api;
GRANT DELETE ON sessions TO workshop_api;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA public TO workshop_api;
