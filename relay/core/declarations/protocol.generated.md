# ClanSocket relay wire contract

Generated from the Go wire types, `core/declarations/wire.generated.json` and `core/declarations/field.declaration.json` by `runtime/protocol/entrypoints`. Do not edit; change the source and run `go run ./runtime/protocol/entrypoints`.

## hosts

| use | address |
| --- | --- |
| HTTP requests: claim, verify, commands, revoke, data requests, stats | `https://api.clansocket.com` |
| Consumer event stream | `wss://ws.clansocket.com/v1/clans/{clanId}/stream` |
| Consumer event stream of a player | `wss://ws.clansocket.com/v1/players/{accountHash}/stream` |
| Plugin socket | `wss://ws.clansocket.com/data` |
| This page, the status badge and the history | `https://clansocket.com` |

## authentication

| scheme | where | how |
| --- | --- | --- |
| Grant | `X-ClanSocket-Grant` header, or the `grant` of the stream's `auth` frame | Two base64url parts joined by a dot: the payload `clan name \n consumer key \n issued at ms \n expires at ms`, and the relay's Ed25519 signature over it. A player's grant holds a key of the account in place of the clan name. The relay checks the signature, the expiry, the clan or the account in the path and its revocation list. |
| Possession proof | the stream's `proof` frame | Your Ed25519 signature over the UTF-8 bytes of the `nonce` string from the `challenge` frame, base64url, checked against the consumer key inside the grant. |
| Request signature | `X-ClanSocket-Timestamp` and `X-ClanSocket-Signature` headers | Your Ed25519 signature over `timestamp \n body`, base64url. The timestamp is unix milliseconds within 30 seconds of the relay's clock, and the body is at most 64 KiB. |
| In-game consent | claim, verify and data requests | The relay asks the plugin and waits for a player to confirm. A clan's claim needs an Owner or Deputy Owner. A player's claim and a verify need the player with the requested name. None of them takes a credential. A data request also needs the grant and a request signature, and the member it names confirms one prompt for every listed switch. |

## status codes

Every error is a status code with an empty body. A refused data request also names its reason.

| route | status | meaning |
| --- | --- | --- |
| `POST /v1/clans/{clanId}/claim` | `200` | confirmed in game |
| `POST /v1/clans/{clanId}/claim` | `400` | an empty clan id, a body that is not JSON, or a missing or malformed field |
| `POST /v1/clans/{clanId}/claim` | `409` | no matching player is online with the plugin |
| `POST /v1/clans/{clanId}/claim` | `429` | too many prompts for this clan or name in a short time |
| `POST /v1/clans/{clanId}/claim` | `504` | nobody confirmed in time; a rejected prompt also ends here |
| `POST /v1/clans/{clanId}/verify` | `200` | confirmed in game |
| `POST /v1/clans/{clanId}/verify` | `400` | an empty clan id, a body that is not JSON, or a missing or malformed field |
| `POST /v1/clans/{clanId}/verify` | `409` | no matching player is online with the plugin |
| `POST /v1/clans/{clanId}/verify` | `429` | too many prompts for this clan or name in a short time |
| `POST /v1/clans/{clanId}/verify` | `504` | nobody confirmed in time; a rejected prompt also ends here |
| `POST /v1/verify` | `200` | confirmed in game |
| `POST /v1/verify` | `400` | an empty clan id, a body that is not JSON, or a missing or malformed field |
| `POST /v1/verify` | `409` | no matching player is online with the plugin |
| `POST /v1/verify` | `429` | too many prompts for this clan or name in a short time |
| `POST /v1/verify` | `504` | nobody confirmed in time; a rejected prompt also ends here |
| `POST /v1/clans/{clanId}/commands` | `200` | accepted |
| `POST /v1/clans/{clanId}/commands` | `400` | an empty clan id or a body the route does not accept |
| `POST /v1/clans/{clanId}/commands` | `401` | the grant is invalid, expired, revoked or for another clan; the timestamp is out of range; or the signature does not verify |
| `POST /v1/clans/{clanId}/revoke` | `200` | accepted |
| `POST /v1/clans/{clanId}/revoke` | `400` | an empty clan id or a body the route does not accept |
| `POST /v1/clans/{clanId}/revoke` | `401` | the grant is invalid, expired, revoked or for another clan; the timestamp is out of range; or the signature does not verify |
| `POST /v1/clans/{clanId}/data-requests` | `200` | the member confirmed; `items` holds what the plugin sent, `sent` and `missing` name the switches that did and did not deliver |
| `POST /v1/clans/{clanId}/data-requests` | `400` | an empty clan id, no `accountHash`, an empty, unknown or repeated switch, a `mode` other than snapshot or window, or `seconds` outside 1 to 300 |
| `POST /v1/clans/{clanId}/data-requests` | `401` | the grant is invalid, expired, revoked or for another clan; the timestamp is out of range; or the signature does not verify |
| `POST /v1/clans/{clanId}/data-requests` | `403` | `{reason: declined}`: the member rejected the prompt, or did not answer it in time |
| `POST /v1/clans/{clanId}/data-requests` | `409` | `{reason: not_connected}`: the member has no plugin socket in this clan, or logged out before any item arrived |
| `POST /v1/clans/{clanId}/data-requests` | `426` | the member's plugin is older than the version that answers a data request |
| `POST /v1/clans/{clanId}/data-requests` | `429` | too many prompts for this clan or this member, or the member already has an open request |
| `POST /v1/players/claim` | `200` | the player confirmed in game |
| `POST /v1/players/claim` | `400` | a body that is not JSON, or a missing or malformed field |
| `POST /v1/players/claim` | `409` | no player with that name is online with the plugin |
| `POST /v1/players/claim` | `426` | the player's plugin is older than 1.2.0 |
| `POST /v1/players/claim` | `429` | too many prompts for this name in a short time |
| `POST /v1/players/claim` | `504` | the player did not confirm in time; a rejected prompt also ends here |
| `GET /v1/players/{accountHash}/stream` | `400` | an empty account hash, before the upgrade |
| `POST /v1/players/{accountHash}/commands, /revoke` | `200` | accepted; `delivered` is 0 once the player ended the approval |
| `POST /v1/players/{accountHash}/commands, /revoke` | `400` | a body the route does not accept, or a command only a clan's grant may send |
| `POST /v1/players/{accountHash}/commands, /revoke` | `401` | the grant is invalid, expired, revoked or for another player; the timestamp is out of range; or the signature does not verify |
| `POST /v1/players/{accountHash}/data-requests` | `409` | `{reason: not_connected}`: the player is offline or ended the approval. The other answers are those of a clan's data request |
| `GET /v1/clans/{clanId}/stream` | `400` | an empty clan id, before the upgrade |
| `public GET routes` | `429` | too many requests from one address |
| `GET /v1/stats/stream` | `503` | the reader cap is reached |
| `GET /v1/history, /v1/incidents, /v1/totals` | `502` | the watchdog is unreachable |

## stream close codes

| code | reason |
| --- | --- |
| `4001` | no grant and proof within the auth window |
| `1008 auth failed` | after `auth_fail`: the grant or the proof was refused |
| `1008 grant revoked` | the grant was revoked while the stream was open, or the player ended it in the plugin |
| `1011 pong timeout` | no WebSocket pong frame answered a ping within the pong deadline |

## stream frames

| frame | direction | fields |
| --- | --- | --- |
| `auth` | consumer to relay | `grant` |
| `challenge` | relay to consumer | `nonce`, a base64url string |
| `proof` | consumer to relay | `signature`, over the nonce string as received |
| `auth_ok` | relay to consumer | none |
| `auth_fail` | relay to consumer | `reason`: `auth expected`, `invalid-grant`, `proof expected`, `invalid-proof` |
| `event` | relay to consumer | `event` (the event type), `id`, `accountHash`, `data` (the plugin's event object) |
| `subscribe` | consumer to relay | `events`, a list of event types that replaces the filter |
| `unsubscribe` | consumer to relay | `events`, removed from the filter; an empty filter delivers every type |

## event fields

### bank_close

The player closed the bank. Sent with the Bank switch.

| field | type | meaning |
| --- | --- | --- |
| `bankValue` | `integer` | Value of the whole bank in coins. |
| `changes` | `ItemChange[]` | What changed while the bank was open. |
| `durationMs` | `integer` | How long the bank was open, in milliseconds. |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |
| `items` | `Item[]` | The bank's contents at closing. |
| `netValue` | `integer` | Value of the changes in coins. |
| `where` | `Where` | Where the player was when it happened. |

### bank_open

The player opened the bank. Sent with the Bank switch.

| field | type | meaning |
| --- | --- | --- |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |
| `items` | `Item[]` | The bank's contents at opening. |

### boosts

Boosted or drained skill levels changed. Sent with the Stat boosts switch.

| field | type | meaning |
| --- | --- | --- |
| `boosts` | `BoostEntry[]` | Every skill whose level differs from its real level. |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |

### chat

A message in the player's clan chat. Sent with the Clan chat switch.

| field | type | meaning |
| --- | --- | --- |
| `channel` | `string` | The chat channel, CLAN. |
| `eventTs` | `integer` | When the game received it, in unix seconds. |
| `kind` | `string` | MESSAGE for a member's message, BROADCAST for a clan broadcast. |
| `senderRsn` | `string or null` | The sender's name. A broadcast holds its category, such as Drop, Pet, Level or Broadcast. CLAN_NOTIF stands for a message without a name. |
| `text` | `string` | The message text without formatting tags. |
| `world` | `integer` | The player's world. |

### clan_roster

The clan's member list. Always sent, on login and on change.

| field | type | meaning |
| --- | --- | --- |
| `clanName` | `string` | The clan's name. |
| `fingerprint` | `string` | Fingerprint of the list, to spot changes. |
| `members` | `ClanRosterMember[]` | Every member as the game shows them. |

### clan_titles_snapshot

The clan's rank titles. Always sent, on login and on change.

| field | type | meaning |
| --- | --- | --- |
| `clanName` | `string` | The clan's name. |
| `fingerprint` | `string` | Fingerprint of the titles, to spot changes. |
| `titles` | `ClanTitleEntry[]` | Every rank that has a title. |

### clue_completed

The player finished a clue scroll. Sent with the Clues switch.

| field | type | meaning |
| --- | --- | --- |
| `cluesCompletedBefore` | `integer` | Clues of that tier completed before this one. |
| `tier` | `string` | BEGINNER, EASY, MEDIUM, HARD, ELITE or MASTER. |
| `total` | `integer` | Clues of that tier completed, this one included. |
| `where` | `Where` | Where the player was when it happened. |

### clue_opened

The player read a clue scroll. Sent with the Clues switch.

| field | type | meaning |
| --- | --- | --- |
| `itemId` | `integer` | The clue scroll's item id. |
| `itemName` | `string` | The clue scroll's name. |
| `tier` | `string` | The clue's tier. |
| `where` | `Where` | Where the player was when it happened. |

### collection_log_entry

A new item entered the collection log. Sent with the Collection log switch.

| field | type | meaning |
| --- | --- | --- |
| `category` | `string or null` | The log category. Null today. |
| `itemId` | `integer or null` | The item id. Null today: the game message carries the name only. |
| `itemName` | `string` | The item's name from the game message. |
| `sourceKind` | `string or null` | What gave the item. Null today. |
| `where` | `Where` | Where the player was when it happened. |

### collection_log_snapshot

The full collection log, read when the player opens it. Sent with the Collection log switch.

| field | type | meaning |
| --- | --- | --- |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |
| `itemCount` | `integer` | Distinct items in the log. |
| `items` | `CollectionLogItem[]` | Every item in the log. |

### combat_achievement_completed

The player completed a combat achievement task. Sent with the Combat achievements switch.

| field | type | meaning |
| --- | --- | --- |
| `bossId` | `integer` | The boss the task belongs to. |
| `bossName` | `string` | The boss's name. |
| `name` | `string` | The task name. |
| `points` | `integer` | Points the task gives. |
| `pointsBefore` | `integer` | The player's points before this task. |
| `taskId` | `integer` | The task id. |
| `taskType` | `string` | The task's type, such as Kill Count or Speed. |
| `tier` | `string` | EASY, MEDIUM, HARD, ELITE, MASTER or GRANDMASTER. |

### combat_achievements_catalog

Every combat achievement task, sent once per session. Sent with the Combat achievements switch.

| field | type | meaning |
| --- | --- | --- |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |
| `tasks` | `CatalogEntry[]` | Every task in the game. |

### combat_achievements_snapshot

The player's completed combat achievement tasks. Sent with the Combat achievements switch.

| field | type | meaning |
| --- | --- | --- |
| `completedTasks` | `CompletedTask[]` | Every completed task. |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |
| `tierCounts` | `object` | Completed tasks per tier, keyed EASY to GRANDMASTER. |
| `totalCompleted` | `integer` | Completed tasks in all tiers. |

### container

The full contents of the inventory, the worn equipment or the seed vault. Sent with the Inventory switch.

| field | type | meaning |
| --- | --- | --- |
| `containerLabel` | `string` | INVENTORY, EQUIPMENT or SEED_VAULT. |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |
| `items` | `Item[]` | The items, one entry per slot. |

### container_delta

What changed in a container. Sent with the Inventory switch, beside the new container snapshot.

| field | type | meaning |
| --- | --- | --- |
| `cause` | `ItemCause or null` | The menu option the player chose just before the change, when there was one. |
| `changes` | `ItemChange[]` | What changed, one entry per item. |
| `containerLabel` | `string` | INVENTORY, EQUIPMENT or SEED_VAULT. |

### damage_dealt

A hit the player dealt. Sent with the Combat switch.

| field | type | meaning |
| --- | --- | --- |
| `amount` | `integer` | The damage. |
| `attackStyle` | `string` | MELEE, RANGED, MAGIC or UNKNOWN. |
| `hitsplatName` | `string or null` | The hitsplat's name. Null today. |
| `hitsplatType` | `integer` | The game's hitsplat type id. |
| `targetId` | `integer or null` | The NPC id. Null for a player. |
| `targetKind` | `string` | NPC or PLAYER. |
| `targetName` | `string or null` | The NPC's name. Null for a player. |

### damage_taken

A hit the player took. Sent with the Combat switch.

| field | type | meaning |
| --- | --- | --- |
| `amount` | `integer` | The damage. |
| `hitsplatName` | `string or null` | The hitsplat's name. Null today. |
| `hitsplatType` | `integer` | The game's hitsplat type id. |
| `sourceId` | `integer or null` | The NPC id, when known. |
| `sourceKind` | `string or null` | NPC, PLAYER or UNKNOWN, from the opponent the player last hit or the monster the player last turned to. |
| `sourceName` | `string or null` | The NPC's name, when known. Never another player's name. |

### death

The player died and respawned. Sent with the Death switch.

| field | type | meaning |
| --- | --- | --- |
| `area` | `string or null` | Death area name. |
| `causeCategory` | `string or null` | pvp, pvm, instance or environment. |
| `causeCombatLevel` | `integer or null` | The NPC's combat level, when known. |
| `causeId` | `integer or null` | The NPC id that killed the player, when known. |
| `causeKind` | `string or null` | NPC, PLAYER or UNKNOWN. |
| `causeName` | `string or null` | The NPC's name, when known. |
| `hpBefore` | `integer or null` | Hitpoints before the killing blow. |
| `plane` | `integer` | Death tile plane. |
| `regionId` | `integer` | Death region id. |
| `regionName` | `string or null` | Death region name. |
| `respawnArea` | `string or null` | Respawn area name. |
| `respawnPlane` | `integer or null` | Respawn tile plane. |
| `respawnRegionId` | `integer or null` | Respawn region id. |
| `respawnRegionName` | `string or null` | Respawn region name. |
| `respawnX` | `integer or null` | Respawn tile x. |
| `respawnY` | `integer or null` | Respawn tile y. |
| `world` | `integer` | The player's world. |
| `x` | `integer` | Death tile x. |
| `y` | `integer` | Death tile y. |

### diaries

The player's achievement diary progress. Sent with the Diaries switch.

| field | type | meaning |
| --- | --- | --- |
| `diaries` | `DiaryEntry[]` | Every diary region and tier with its state. |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |

### diary_completed

The player completed an achievement diary tier. Sent with the Diaries switch.

| field | type | meaning |
| --- | --- | --- |
| `diariesCompletedBefore` | `integer` | Diaries of that tier completed before this one. |
| `region` | `string` | The diary region, such as ARDOUGNE or KOUREND. |
| `tier` | `string` | EASY, MEDIUM, HARD or ELITE. |
| `where` | `Where` | Where the player was when it happened. |

### farming_patch

A farming patch the player can see changed state. Sent with the Farming patches switch.

| field | type | meaning |
| --- | --- | --- |
| `value` | `integer` | The varbit's new value, which encodes the patch state. |
| `varbitId` | `integer` | The patch's game varbit id. |
| `where` | `Where` | Where the player was when it happened. |

### identity

Who the player is and which clan they are in. Always sent, on login and when it changes.

| field | type | meaning |
| --- | --- | --- |
| `accountHash` | `string` | The account's stable id, an unsigned 64-bit number as text. It does not change with the name. |
| `accountType` | `string` | NORMAL, IRONMAN, ULTIMATE_IRONMAN, HARDCORE_IRONMAN, GROUP_IRONMAN, HARDCORE_GROUP_IRONMAN or UNRANKED_GROUP_IRONMAN. |
| `activity` | `string or null` | The world's activity text from the world list. |
| `clanJoinedAt` | `string or null` | When the player joined the clan, ISO 8601. |
| `clanMemberCount` | `integer or null` | Members in the clan. |
| `clanName` | `string or null` | The player's clan, null outside a clan. |
| `clanOnlineCount` | `integer or null` | Members online now. |
| `clanRank` | `string or null` | The player's rank title in the clan. |
| `pluginVersion` | `string` | The plugin's version. |
| `rsn` | `string` | The player's RuneScape name. |
| `schemaVersion` | `integer` | The plugin's protocol version. |
| `sessionStart` | `string` | When this login session started, ISO 8601. |
| `world` | `integer` | The player's world. |
| `worldTypes` | `string[]` | The world's types, such as MEMBERS or PVP. |

### interacting

The player started interacting with an NPC or another player. Sent with the Combat switch.

| field | type | meaning |
| --- | --- | --- |
| `targetId` | `integer or null` | The NPC id. Null for a player. |
| `targetKind` | `string` | NPC, PLAYER or UNKNOWN. |
| `targetName` | `string or null` | The NPC's name. Null for a player. |

### level_up

The player gained a level. Sent with the Level-ups switch.

| field | type | meaning |
| --- | --- | --- |
| `level` | `integer` | The new level. |
| `levelBefore` | `integer` | The level before. |
| `skill` | `string` | The skill, such as ATTACK. |
| `where` | `Where` | Where the player was when it happened. |
| `xpBefore` | `integer` | Total experience before. |
| `xpGained` | `integer` | Experience gained since the last reading. |

### location

The player's position. Sent with the Location switch.

| field | type | meaning |
| --- | --- | --- |
| `area` | `string or null` | Area name, the same text as regionName. |
| `plane` | `integer` | Tile plane. |
| `region` | `integer` | Region id. |
| `regionName` | `string or null` | Region name. |
| `x` | `integer` | Tile x. |
| `y` | `integer` | Tile y. |

### login_state

The player logged in or returned to the login screen. Always sent.

| field | type | meaning |
| --- | --- | --- |
| `state` | `string` | LOGGED_IN or LOGIN_SCREEN. |

### loot

Loot the player received. Sent with the Loot switch.

| field | type | meaning |
| --- | --- | --- |
| `items` | `Item[]` | The items dropped. |
| `kc` | `integer or null` | The player's kill count for that source, when known. |
| `source` | `string or null` | The source's name. Null for loot from a player. |
| `sourceId` | `integer or null` | The NPC id, when the source is an NPC. |
| `sourceLevel` | `integer` | The source's combat level, 0 when it has none. |
| `sourceType` | `string` | What dropped it, such as NPC, EVENT or PICKPOCKET. |
| `where` | `Where` | Where the player was when it happened. |

### menu_action

A menu option the player chose on an object, NPC, item or emote. Sent with the Menu actions switch.

| field | type | meaning |
| --- | --- | --- |
| `action` | `string` | The game's menu action type. |
| `id` | `integer` | The target's id. |
| `option` | `string` | The option text, such as Attack or Bank. |
| `target` | `string` | The target text without formatting tags. |
| `targetKind` | `string or null` | NPC, GAME_OBJECT, ITEM or EMOTE. Null for any other target. |

### pet_drop

The player received a pet. Sent with the Pet drops switch.

| field | type | meaning |
| --- | --- | --- |
| `message` | `string` | The game message that announced it. |
| `petItemId` | `integer or null` | The pet's item id. |
| `petName` | `string or null` | The pet's name. |
| `sourceId` | `integer or null` | That NPC's id, when known. |
| `sourceKind` | `string or null` | What the player was fighting, when known. |
| `sourceName` | `string or null` | That NPC's name, when known. |
| `trigger` | `string` | FOLLOWING, SNEAKING or BAGGED: how the game delivered the pet. |
| `where` | `Where` | Where the player was when it happened. |

### prayers

The player's active prayers changed. Sent with the Prayer switch.

| field | type | meaning |
| --- | --- | --- |
| `active` | `PrayerActive[]` | Every prayer now active. |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |

### quest_completed

The player completed a quest. Sent with the Quests switch.

| field | type | meaning |
| --- | --- | --- |
| `id` | `integer` | The quest id. |
| `name` | `string` | The quest name. |
| `questsCompletedBefore` | `integer` | Quests completed before this one. |
| `where` | `Where` | Where the player was when it happened. |

### quests

The player's quest list. Sent with the Quests switch.

| field | type | meaning |
| --- | --- | --- |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |
| `quests` | `QuestEntry[]` | Every quest with its state. |

### rune_pouch

The rune pouch's contents. Sent with the Rune pouch switch.

| field | type | meaning |
| --- | --- | --- |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |
| `slots` | `RunePouchSlot[]` | Each filled slot. |

### slayer

The player's slayer task. Sent with the Slayer switch.

| field | type | meaning |
| --- | --- | --- |
| `area` | `integer` | The assigned area's game id, 0 for none. |
| `areaName` | `string or null` | The assigned area's name. |
| `bossId` | `integer` | The boss's game id on a boss task. |
| `bossName` | `string or null` | The boss's name. Null today. |
| `count` | `integer` | Kills left on the task. |
| `countOriginal` | `integer` | Kills assigned. |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |
| `master` | `integer` | The slayer master's game id. |
| `masterName` | `string or null` | The slayer master's name. |
| `points` | `integer` | Slayer points. |
| `target` | `integer` | The task's game id. |
| `targetName` | `string or null` | The task's name. |
| `tasksCompleted` | `integer` | Tasks completed in a row. |
| `wildyTasksCompleted` | `integer` | Wilderness tasks completed. |

### stats

The player's full skills table, after a login, a new connection or the switch turned on. A later change arrives as xp_gained or level_up. Sent with the Skills snapshot switch.

| field | type | meaning |
| --- | --- | --- |
| `hash` | `string` | Fingerprint of the snapshot. The relay drops a snapshot with the same hash as the last one of its type. |
| `skills` | `SkillEntry[]` | Every skill. |

### status_effect

Poison, venom, disease or cold started or ended. Sent with the Status effects switch.

| field | type | meaning |
| --- | --- | --- |
| `active` | `boolean` | True when it started, false when it ended. |
| `effect` | `string` | POISON, VENOM, DISEASE or COLD. |
| `where` | `Where` | Where the player was when it happened. |

### vitals

Hitpoints, prayer, run energy, weight or special attack changed. Sent with the Vitals switch.

| field | type | meaning |
| --- | --- | --- |
| `energy` | `integer` | Run energy, 0 to 100. |
| `hitpoints` | `integer` | Current hitpoints. |
| `maxHitpoints` | `integer` | Hitpoints level. |
| `maxPrayer` | `integer` | Prayer level. |
| `prayer` | `integer` | Current prayer points. |
| `spec` | `integer` | Special attack energy, 0 to 100. |
| `weight` | `integer` | Carried weight in kilograms. |

### world_hop

The player changed worlds. Sent with the Location switch.

| field | type | meaning |
| --- | --- | --- |
| `fromWorld` | `integer` | The world left. |
| `toWorld` | `integer` | The world joined. |

### xp_gained

The player gained experience. Sent with the XP gains switch.

| field | type | meaning |
| --- | --- | --- |
| `delta` | `integer` | Experience gained. |
| `skill` | `string` | The skill, such as ATTACK. |
| `xp` | `integer` | Total experience in the skill after the gain. |

## shapes

| shape | fields |
| --- | --- |
| `BoostEntry` | { skill: skill name, diff: boosted level minus real level } |
| `CatalogEntry` | { taskId, name, description, tier, taskType, points, bossId, bossName } |
| `ClanRosterMember` | { name: member name, rank: rank title, joinedAt: join date as ISO 8601 or null } |
| `ClanTitleEntry` | { rank: rank number, titleId: title id, title: title text } |
| `CollectionLogItem` | { itemId, quantity, name, price, category or null } |
| `CompletedTask` | { taskId: task id, name: task name or null } |
| `DiaryEntry` | { region: diary region, tier: diary tier, complete: true when done } |
| `Item` | { id: item id, qty: quantity, name: item name, price: value of one item in coins, slot: container slot, or -1 for loot, bankTab: bank tab number or null } |
| `ItemCause` | { action: the menu action type, option: the menu option, target: the menu target, empty for another player, id: the target id } |
| `ItemChange` | { id: item id, qty: change in quantity, positive when gained and negative when lost, name: item name, price: value of one item in coins } |
| `PrayerActive` | { id: prayer id, name: prayer name } |
| `QuestEntry` | { id: quest id, name: quest name, state: NOT_STARTED, IN_PROGRESS or FINISHED } |
| `RunePouchSlot` | { slot, itemId, qty, name, price } |
| `SkillEntry` | { name: skill name, level: real level, boosted: current boosted level, xp: total experience } |
| `Where` | { world, x, y, plane, regionId, regionName, area }, each null when unknown |

## endpoints

| method | path | auth | request | response |
| --- | --- | --- | --- | --- |
| WS | `/data` | game identity (accountHash, clanName, clanRank) | hello, batch, claim_consent_response, player_consent_response, player_grants, rsn_verify_response, clan_config_request, data_request_response, data_request_items | welcome, identity_ok, ack {seq} for each accepted batch, refused {seq, reason, resend: pause\|identity\|never} for a batch the relay took no event of, reidentify, error, and relay-to-plugin commands; a batch carries {seq, run, origin}, and one at or below its account's highest origin of the run is acknowledged and dropped |
| WS | `GET /v1/clans/{clanId}/stream` | grant + possession proof, refused once revoked | auth, proof, subscribe, unsubscribe; pong control frames | challenge, auth_ok, auth_fail, event {event, id, accountHash, data}; ping control frames; closed on revoke |
| POST | `POST /v1/clans/{clanId}/commands` | grant + request signature | {type, payload, accountHash?}; accountHash addresses one member's sockets | {data:{delivered}} |
| POST | `POST /v1/clans/{clanId}/revoke` | grant + request signature | {} | {data:{revoked, closed}}; the grant is refused until its expiry, held in memory |
| POST | `POST /v1/clans/{clanId}/claim` | in-game owner or deputy consent | {consumerKey, requestingName, requestedRsn} | {data:{grant, confirmedBy:{rsn, clanRank}, clanProof}} · 409 · 429 · 504 |
| POST | `POST /v1/clans/{clanId}/verify` | in-game rsn holder consent | {requestedRsn, requestingName} | {data:{rsn, accountHash}} · 409 · 429 · 504 |
| POST | `POST /v1/verify` | in-game rsn holder consent, any clan or none | {requestedRsn, requestingName} | {data:{rsn, accountHash}} · 409 · 429 · 504 |
| POST | `POST /v1/clans/{clanId}/data-requests` | grant + request signature, then the member's in-game consent | {accountHash, requestingName, requester, switches, mode: snapshot\|window, seconds: 1..300}; one member, one prompt for every listed switch | {data:{items:[{switch, event, data}], sent, missing}} · 403 {reason:declined} · 409 {reason:not_connected} · 426 · 429; held open through the prompt and then `seconds`; nothing is stored and no item reaches a clan stream |
| POST | `POST /v1/players/claim` | in-game consent of the player with that name, any clan or none | {consumerKey, requestingName, requestedRsn} | {data:{grant, rsn, accountHash}} · 409 · 426 · 429 · 504 |
| WS | `GET /v1/players/{accountHash}/stream` | the player's grant + possession proof, refused once revoked | as on a clan's stream | as on a clan's stream, with this player's events alone. Clan chat, the roster and the rank titles stay out, and the stream is silent once the player ends the approval |
| POST | `POST /v1/players/{accountHash}/commands` | the player's grant + request signature | {type: broadcast, payload} | {data:{delivered}} |
| POST | `POST /v1/players/{accountHash}/revoke` | the player's grant + request signature | {} | {data:{revoked, closed}} |
| POST | `POST /v1/players/{accountHash}/data-requests` | the player's grant + request signature, then the player's in-game consent | as for a clan, with the `accountHash` of the path | as for a clan |
| GET | `GET /v1/stats` | none, rate-limited per address | none | the relay-wide `Stats` snapshot as JSON; no clan, member or payload data |
| SSE | `GET /v1/stats/stream` | none, rate-limited per address, capped readers (503) | none | `event: stats` frames carrying the `Stats` snapshot, sent on change and at most once per second |
| GET | `GET /v1/history?range=24h\|7d\|30d\|90d` | none, rate-limited per address | none | uptime share, peaks, at most 288 merged samples and one row per day for the range, from the watchdog beside the relay |
| GET | `GET /v1/incidents` | none, rate-limited per address | none | every unreachable, slow and restart incident of the last 90 days, newest first, with the uptime share of each range and of each day, from the watchdog |
| GET | `GET /v1/totals` | none, rate-limited per address | none | the counts of the relay's earlier runs and of the present one, from the watchdog. Their sum outlives a restart |
| GET | `GET /v1/status.svg` | none, rate-limited per address | none | an SVG badge with the relay state, the plugins online and the 24-hour uptime from the watchdog; other sites may embed it |
| GET | `GET /` | none | none | the relay insight page; its assets under `/assets/`, self-hosted, under a self-only content security policy and cross-origin isolation |
| GET | `GET /.well-known/security.txt` | none | none | the security contact |
| GET | `GET /llms.txt` | none | none | a short text for an agent that reads the site, with links to the reference and the figures |
| GET | `GET /llms/reference.md` | none | none | this contract as Markdown |

## plugin → relay

The frozen plugin's frames, read from `dir:../plugin`, protocol version 1. Every frame is flat: its fields sit beside `type`.

| frame | fields |
| --- | --- |
| `batch` | `events`, `tick` |
| `claim_consent_response` | `action`, `clanProof`, `requestId` |
| `clan_config_request` | none |
| `data_request_items` | `items`, `requestId` |
| `data_request_response` | `action`, `clanProof`, `requestId` |
| `hello` | `protocolVersion`, `token` |
| `player_consent_response` | `action`, `clanProof`, `requestId` |
| `player_grants` | `accountHash`, `grantIds` |
| `rsn_verify_response` | `action`, `clanProof`, `requestId` |

### batch events

Every event the plugin batches. The relay reads `identity` and `login_state`, and fans every event to the clan's consumers as `{type:event, event, id, accountHash, data}`, with the event object as `data`.

| event | fields |
| --- | --- |
| `bank_close` | `bankValue`, `changes`, `durationMs`, `hash`, `items`, `netValue`, `where` |
| `bank_open` | `hash`, `items` |
| `boosts` | `boosts`, `hash` |
| `chat` | `channel`, `eventTs`, `kind`, `senderRsn`, `text`, `world` |
| `clan_roster` | `clanName`, `fingerprint`, `members` |
| `clan_titles_snapshot` | `clanName`, `fingerprint`, `titles` |
| `clue_completed` | `cluesCompletedBefore`, `tier`, `total`, `where` |
| `clue_opened` | `itemId`, `itemName`, `tier`, `where` |
| `collection_log_entry` | `category`, `itemId`, `itemName`, `sourceKind`, `where` |
| `collection_log_snapshot` | `hash`, `itemCount`, `items` |
| `combat_achievement_completed` | `bossId`, `bossName`, `name`, `points`, `pointsBefore`, `taskId`, `taskType`, `tier` |
| `combat_achievements_catalog` | `hash`, `tasks` |
| `combat_achievements_snapshot` | `completedTasks`, `hash`, `tierCounts`, `totalCompleted` |
| `container` | `containerLabel`, `hash`, `items` |
| `container_delta` | `cause`, `changes`, `containerLabel` |
| `damage_dealt` | `amount`, `attackStyle`, `hitsplatName`, `hitsplatType`, `targetId`, `targetKind`, `targetName` |
| `damage_taken` | `amount`, `hitsplatName`, `hitsplatType`, `sourceId`, `sourceKind`, `sourceName` |
| `death` | `area`, `causeCategory`, `causeCombatLevel`, `causeId`, `causeKind`, `causeName`, `hpBefore`, `plane`, `regionId`, `regionName`, `respawnArea`, `respawnPlane`, `respawnRegionId`, `respawnRegionName`, `respawnX`, `respawnY`, `world`, `x`, `y` |
| `diaries` | `diaries`, `hash` |
| `diary_completed` | `diariesCompletedBefore`, `region`, `tier`, `where` |
| `farming_patch` | `value`, `varbitId`, `where` |
| `identity` | `accountHash`, `accountType`, `activity`, `clanJoinedAt`, `clanMemberCount`, `clanName`, `clanOnlineCount`, `clanRank`, `pluginVersion`, `rsn`, `schemaVersion`, `sessionStart`, `world`, `worldTypes` |
| `interacting` | `targetId`, `targetKind`, `targetName` |
| `level_up` | `level`, `levelBefore`, `skill`, `where`, `xpBefore`, `xpGained` |
| `location` | `area`, `plane`, `region`, `regionName`, `x`, `y` |
| `login_state` | `state` |
| `loot` | `items`, `kc`, `source`, `sourceId`, `sourceLevel`, `sourceType`, `where` |
| `menu_action` | `action`, `id`, `option`, `target`, `targetKind` |
| `pet_drop` | `message`, `petItemId`, `petName`, `sourceId`, `sourceKind`, `sourceName`, `trigger`, `where` |
| `prayers` | `active`, `hash` |
| `quest_completed` | `id`, `name`, `questsCompletedBefore`, `where` |
| `quests` | `hash`, `quests` |
| `rune_pouch` | `hash`, `slots` |
| `slayer` | `area`, `areaName`, `bossId`, `bossName`, `count`, `countOriginal`, `hash`, `master`, `masterName`, `points`, `target`, `targetName`, `tasksCompleted`, `wildyTasksCompleted` |
| `stats` | `hash`, `skills` |
| `status_effect` | `active`, `effect`, `where` |
| `vitals` | `energy`, `hitpoints`, `maxHitpoints`, `maxPrayer`, `prayer`, `spec`, `weight` |
| `world_hop` | `fromWorld`, `toWorld` |
| `xp_gained` | `delta`, `skill`, `xp` |

## relay → plugin

Every frame the relay writes to a plugin socket, flat, with the fields the plugin reads.

| frame | fields |
| --- | --- |
| `welcome` | `sessionId` |
| `identity_ok` | none |
| `ack` | `seq` |
| `refused` | `reason`, `resend`, `seq` |
| `reidentify` | none |
| `error` | `reason` |
| `broadcast` | `message` |
| `clan_reminder` | `clanName`, `reason` |
| `clan_config_push` | `payload` |
| `rsn_verify_request` | `expiresAt`, `requestId`, `requestedRsn`, `requestingDisplayName` |
| `rsn_verify_cancelled` | `requestId` |
| `claim_consent_request` | `expiresAt`, `requestId`, `requestedClanName`, `requestedRsn`, `requestingDisplayName` |
| `claim_consent_cancelled` | `requestId` |
| `player_consent_request` | `expiresAt`, `requestId`, `requestedRsn`, `requestingDisplayName` |
| `player_consent_cancelled` | `requestId` |
| `player_grant` | `expiresAt`, `grantId`, `requestingDisplayName` |
| `data_request` | `expiresAt`, `mode`, `requestId`, `requester`, `requestingDisplayName`, `seconds`, `switches` |
| `data_request_cancelled` | `requestId` |

## consumer commands

What a consumer sends on `POST /v1/clans/{clanId}/commands` as `{type, payload}`. The relay copies the listed `payload` fields flat into the plugin frame and drops every other field.

| command | payload fields |
| --- | --- |
| `broadcast` | `message` |
| `clan_config_push` | the consumer's `payload` object, carried as the frame's `payload` |
| `clan_reminder` | `reason`, `clanName` |

## structures

### Envelope

the body of the plugin's `batch` frame on `/data`

| field | json | type |
| --- | --- | --- |
| Seq | `seq` | `int64` |
| Run | `run` | `string` |
| Origin | `origin` | `int64` |
| Tick | `tick` | `int64` |
| Events | `events` | `[]types.Event` |

### Event

one item inside a batch; `type` selects the shape, `hash` marks a snapshot the relay deduplicates per type and container

| field | json | type |
| --- | --- | --- |
| Type | `type` | `string` |
| Hash | `hash` | `string` |
| ContainerLabel | `containerLabel` | `string` |

### Identity

what the relay reads from the identity event; the clan name folds into the tenant key

| field | json | type |
| --- | --- | --- |
| AccountHash | `accountHash` | `string` |
| RSN | `rsn` | `string` |
| ClanName | `clanName` | `string` |
| ClanRank | `clanRank` | `string` |
| PluginVersion | `pluginVersion` | `string` |
| LoggedIn | `loggedIn` | `bool` |
| ObservedAt | `observedAt` | `int64` |

### Tagged

a payload the relay fans to consumers, tagged with its resolved clan

| field | json | type |
| --- | --- | --- |
| ClanID | `clanId` | `string` |
| AccountHash | `accountHash` | `string` |
| EventType | `eventType` | `string` |
| ReceivedAt | `receivedAt` | `int64` |
| Body | `body` | `json.RawMessage` |

### Frame

a relay-to-plugin frame; its fields sit flat beside `type`

| field | json | type |
| --- | --- | --- |
| Type | `type` | `string` |

## stats

The body of `GET /v1/stats` and of each `event: stats` frame on `GET /v1/stats/stream`, schema 1. Fields are only ever added; a consumer ignores a field it does not know. Every figure is relay-wide and carries no clan, member, account or payload data.

| field | type | meaning |
| --- | --- | --- |
| `schema` | `int` | payload schema version; fields are only ever added |
| `relay` | `object` | what this relay is and how it is configured |
| `relay.version` | `string` | release version |
| `relay.commit` | `string` | source revision |
| `relay.builtAt` | `string` | source revision time |
| `relay.goVersion` | `string` | Go toolchain |
| `relay.protocolVersion` | `int` | plugin protocol version |
| `relay.contractSha256` | `string` | sha256 of the generated wire contract |
| `relay.startedAtMs` | `int64` | start of the relay, kept across a handover, unix ms |
| `relay.serverTimeMs` | `int64` | time of this snapshot, unix ms |
| `relay.signingKey` | `string` | grant signing public key, base64url ed25519 |
| `relay.signingKeyFingerprint` | `string` | sha256 of the signing public key, hex |
| `relay.grantLifetimeSeconds` | `int64` | lifetime of a claimed grant |
| `relay.limits` | `object` | operating limits |
| `relay.limits.identityFreshnessSeconds` | `int64` | age after which a plugin must identify again |
| `relay.limits.unauthedBurst` | `float64` | frames an unidentified socket may send at once |
| `relay.limits.unauthedRefillPerSecond` | `float64` | frame refill rate before identity |
| `relay.limits.authedBurst` | `float64` | frames an identified socket may send at once |
| `relay.limits.authedRefillPerSecond` | `float64` | frame refill rate after identity |
| `relay.limits.socketsPerAccount` | `int` | plugin sockets one account may hold |
| `relay.limits.pluginFrameBytesMax` | `int64` | largest plugin frame |
| `relay.limits.streamFrameBytesMax` | `int64` | largest consumer stream frame |
| `relay.limits.streamBufferEvents` | `int` | events held for a slow stream before drops |
| `relay.limits.identityTimeoutSeconds` | `int64` | time a plugin has to identify |
| `relay.limits.pluginPingIntervalSeconds` | `int64` | plugin ping interval |
| `relay.limits.pluginPongTimeoutSeconds` | `int64` | plugin pong deadline |
| `relay.limits.streamAuthTimeoutSeconds` | `int64` | time a stream has to prove its grant |
| `relay.limits.streamPingIntervalSeconds` | `int64` | stream ping interval |
| `relay.limits.streamPongTimeoutSeconds` | `int64` | stream pong deadline |
| `relay.limits.consentWaitSeconds` | `int64` | time a claim, verify or data request prompt waits for the player |
| `relay.limits.upgradeBurst` | `float64` | plugin connections one address may open at once |
| `relay.limits.upgradeRefillPerSecond` | `float64` | plugin connection refill rate per address |
| `relay.limits.consentBurst` | `float64` | prompts one clan, or one member for a data request, may receive at once |
| `relay.limits.consentRefillPerSecond` | `float64` | prompt refill rate per clan and per member |
| `relay.limits.promptBurst` | `float64` | claim and verify prompts one address may send at once to one clan or player |
| `relay.limits.promptRefillPerSecond` | `float64` | claim and verify prompt refill rate per address and clan or player |
| `relay.limits.dataRequestSecondsMax` | `int64` | longest wait for a snapshot, or longest window, of one data request |
| `relay.limits.dataRequestBytesMax` | `int64` | event bytes one data request collects before it answers |
| `live` | `object` | the relay at this moment |
| `live.pluginsOnline` | `int` | plugins connected at this moment, with and without an identity |
| `live.pluginsAuthenticated` | `int` | connected plugins whose game client reported a player |
| `live.streamsOpen` | `int` | open consumer streams |
| `live.consumersOnline` | `int` | distinct consumer keys holding a stream |
| `live.clansLive` | `int` | clans with at least one identified plugin, as a count |
| `live.clansStreamed` | `int` | clans with at least one open stream, as a count |
| `live.playersStreamed` | `int` | players with at least one open stream of their own, as a count |
| `live.revocationsHeld` | `int` | revoked grants held until their expiry |
| `live.eventsInPerSecond` | `float64` | events accepted per second, 10 s window |
| `live.eventsOutPerSecond` | `float64` | events delivered per second, 10 s window |
| `live.bytesInPerSecond` | `float64` | bytes received per second, 10 s window |
| `live.bytesOutPerSecond` | `float64` | bytes sent per second, 10 s window |
| `totals` | `object` | counts since the relay started |
| `totals.pluginConnections` | `uint64` | connections plugins opened; a client that connects again counts again |
| `totals.pluginAuthentications` | `uint64` | plugin connections that reported a player |
| `totals.streamConnections` | `uint64` | streams services opened; a service that connects again counts again |
| `totals.streamAuthentications` | `uint64` | streams that proved their grant |
| `totals.eventsAccepted` | `uint64` | plugin events accepted |
| `totals.eventsDelivered` | `uint64` | event frames written to consumer streams |
| `totals.bytesIn` | `uint64` | bytes received from plugins and consumers |
| `totals.bytesOut` | `uint64` | bytes sent to plugins and consumers |
| `totals.claims` | `map[string]uint64` | clan claims by outcome |
| `totals.playerClaims` | `map[string]uint64` | requests for one player's own data by outcome |
| `totals.verifies` | `map[string]uint64` | name verifications by outcome |
| `totals.dataRequests` | `map[string]uint64` | one-time member data requests by outcome |
| `totals.commandRequests` | `map[string]uint64` | command requests by outcome |
| `totals.commands` | `map[string]uint64` | accepted commands by type |
| `totals.commandFramesSent` | `uint64` | command frames written to plugin sockets |
| `totals.revokes` | `map[string]uint64` | revoke requests by outcome |
| `totals.streamsRevoked` | `uint64` | streams closed by a revoke |
| `latency` | `object` | round trips and session lengths |
| `latency.pluginPingP50Ms` | `float64 or null` | plugin ping round trip, median bucket bound; null before the first ping |
| `latency.pluginPingP95Ms` | `float64 or null` | plugin ping round trip, 95th percentile bucket bound; null before the first ping |
| `latency.pluginPingP99Ms` | `float64 or null` | plugin ping round trip, 99th percentile bucket bound; null before the first ping |
| `latency.streamPingP50Ms` | `float64 or null` | stream ping round trip, median bucket bound; null before the first pong |
| `latency.streamPingP95Ms` | `float64 or null` | stream ping round trip, 95th percentile bucket bound; null before the first pong |
| `latency.streamPingP99Ms` | `float64 or null` | stream ping round trip, 99th percentile bucket bound; null before the first pong |
| `latency.pluginSessionP50Seconds` | `float64 or null` | closed plugin session length, median bucket bound; null before the first close |
| `latency.streamSessionP50Seconds` | `float64 or null` | closed stream length, median bucket bound; null before the first close |
| `health` | `object` | refusals, drops and disconnects |
| `health.refusals` | `map[string]uint64` | plugin telemetry refused, by reason |
| `health.pluginDisconnects` | `map[string]uint64` | plugin sockets closed, by cause |
| `health.streamDisconnects` | `map[string]uint64` | consumer streams closed, by cause |
| `health.streamAuthFailures` | `map[string]uint64` | stream handshakes refused, by reason |
| `health.duplicates` | `uint64` | replayed batches and repeated snapshots dropped |
| `health.throttled` | `uint64` | frames refused by a rate limit |
| `health.slowConsumerDrops` | `uint64` | events dropped for a full stream buffer |
| `health.protocolRefusals` | `uint64` | plugins refused for another protocol version |
| `health.identityTimeouts` | `uint64` | plugin connections closed with no player reported in time, as at the login screen or with no clan |
| `health.dedupRatio` | `float64 or null` | duplicates over accepted plus duplicates; null before the first event |
| `health.deliveryRatio` | `float64 or null` | delivered over delivered plus dropped; null before the first delivery |
| `health.fanOutRatio` | `float64 or null` | events delivered per event accepted; null before the first event |
| `mix` | `map[string]uint64` | accepted events per plugin event type, relay-wide; unknown types count as other |
| `process` | `object` | the relay process |
| `process.memoryBytes` | `uint64` | memory obtained from the system |
| `process.heapBytes` | `uint64` | live heap |
| `process.goroutines` | `int` | running goroutines |
| `process.gcCycles` | `uint32` | completed garbage collections |
| `process.gcPauseMs` | `float64` | last garbage collection pause |
| `process.openFiles` | `int` | open file descriptors |

## actions and states

- consent actions: `confirm`, `reject`; a running data request also takes `stop`
- data request modes: `snapshot`, `window`; the plugin version that answers a data request: `1.1.0` or later
- stream switches: `streamSkillsSnapshot`, `streamXpGains`, `streamLevelUps`, `streamCombat`, `streamDeath`, `streamSlayer`, `streamVitals`, `streamPrayer`, `streamBoosts`, `streamStatusEffects`, `streamLocation`, `streamInventory`, `streamBank`, `streamRunePouch`, `streamLoot`, `streamPetDrops`, `streamQuests`, `streamDiaries`, `streamClues`, `streamCollectionLog`, `streamCombatAchievements`, `sendClanChat`, `streamMenuActions`, `streamFarming`
- login states: `LOGGED_IN`, `LOGIN_SCREEN`
- command headers: `X-ClanSocket-Grant`, `X-ClanSocket-Timestamp`, `X-ClanSocket-Signature`
