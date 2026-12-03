# IstkharMusic

Premium Telegram music bot (Go + TDLib + ntgcalls). Updates: https://t.me/betabot_hub · Support: https://t.me/betabot_support

## Features
Kavya-style premium UI: small-caps start/help menus, a compact player (progress bar, ▷ II ↻ ‣‣I ▢, -15ˢ More 15ˢ+) with a More panel (mute, autoplay, playlist), fixed button colours,
autoplay, queue, playlists, VC logger (`/vclogger on`), link remover (`/linkremove on`), bio remover (`/bioremove on`),
`/approve` exemptions, `/bdata` daily growth report, `/vc` status, daily 7 AM IST auto promo + `/selfpromo run`,
play logger to `LOGGER_ID`, blacklist, welcome panel when added to a group.

## Thumbnail & error logger
Every now-playing card uses a neon player thumbnail (`thumb/render.py`, Pillow) with "Made By @NotyAlexx" at the bottom, for the main bot and all clones (a clone's own `/setthumb` still wins). It needs `BASE_URL` on a VPS (auto on Heroku/Railway).
Runtime errors of the main bot and clones are posted to `ERROR_LOGGER_ID` (default `-1004392214389`; add the main bot to that group).

## GitHub repo upload (owner only)
`/gitconfig username email token` (valid 5 min, your message is auto-deleted), then reply to a `.zip` with `/gitupload repo_name private|public branch_name` (alias `/gt`). Uses the GitHub API directly, no `git` needed. Token needs the `repo` scope.

## Deploy

[![Deploy to Heroku](https://www.herokucdn.com/deploy/button.svg)](https://heroku.com/deploy?template=https://github.com/TEAM-ISTKHAR/IstkharMusic)
[![Deploy on Railway](https://railway.com/button.svg)](https://railway.app/new/template?template=https://github.com/TEAM-ISTKHAR/IstkharMusic)

1. Fill `.env` (API_ID, API_HASH, TOKEN, STRING1, MONGO_URI, OWNER_ID, LOGGER_ID). Shruti API is already set; set `RITESH_API_KEY` to your own Ritesh key (see `sample.env`).
2. **VPS:** `bash deploy/vps.sh`  (or `docker compose up -d --build`)
3. **Heroku:** use the Deploy button / `heroku stack:set container` + `git push heroku`; set `HEROKU_APP_NAME`.
4. **Railway:** New Project → Deploy from repo (uses `railway.json`/Dockerfile); add the same variables.

The banner is served by the bot itself at `/banner.jpg` (needs `BASE_URL` on VPS; auto on Heroku/Railway).
Or set `START_IMG`, `PLAY_IMG`, etc. to any public image URL.

## License
Maintained by [TEAM-ISTKHAR](https://github.com/TEAM-ISTKHAR). GPL-3.0; original copyright notices are kept as the license requires (see LICENSE).
