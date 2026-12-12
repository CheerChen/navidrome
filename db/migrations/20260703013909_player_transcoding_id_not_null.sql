-- Fork-only migration.
--
-- player.transcoding_id is nullable with no default, so an insert that omits the column stores
-- NULL. model.Player scans it into a string, so FindMatch fails on such a row and Register then
-- creates a new player on every session. The fork's refactor/pi-prune build dropped the field and
-- left NULL rows behind. Normalise them and make the column NOT NULL DEFAULT ''.
--
-- The version sits one second after the last upstream migration of v0.63.2 so that later upstream
-- migrations still sort after it: goose refuses unapplied migrations older than the current version.

-- +goose Up
-- +goose StatementBegin
update player set transcoding_id = '' where transcoding_id is null;

create table player_dg_tmp
(
	id varchar(255) not null
		primary key,
	name varchar not null,
	user_agent varchar,
	user_id varchar not null
		references user (id)
			on update cascade on delete cascade,
	client varchar not null,
	ip varchar,
	last_seen timestamp,
	max_bit_rate int default 0,
	transcoding_id varchar default '' not null,
	report_real_path bool default FALSE not null,
	scrobble_enabled bool default true
);

insert into player_dg_tmp(
	id, name, user_agent, user_id, client, ip, last_seen, max_bit_rate,
	transcoding_id, report_real_path, scrobble_enabled
)
select
	id, name, user_agent, user_id, client, ip, last_seen, max_bit_rate,
	transcoding_id, report_real_path, scrobble_enabled
from player;

drop table player;
alter table player_dg_tmp rename to player;

create index if not exists player_match
	on player (client, user_agent, user_id);
create index if not exists player_name
	on player (name);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
create table player_dg_tmp
(
	id varchar(255) not null
		primary key,
	name varchar not null,
	user_agent varchar,
	user_id varchar not null
		references user (id)
			on update cascade on delete cascade,
	client varchar not null,
	ip varchar,
	last_seen timestamp,
	max_bit_rate int default 0,
	transcoding_id varchar,
	report_real_path bool default FALSE not null,
	scrobble_enabled bool default true
);

insert into player_dg_tmp(
	id, name, user_agent, user_id, client, ip, last_seen, max_bit_rate,
	transcoding_id, report_real_path, scrobble_enabled
)
select
	id, name, user_agent, user_id, client, ip, last_seen, max_bit_rate,
	transcoding_id, report_real_path, scrobble_enabled
from player;

drop table player;
alter table player_dg_tmp rename to player;

create index if not exists player_match
	on player (client, user_agent, user_id);
create index if not exists player_name
	on player (name);
-- +goose StatementEnd
