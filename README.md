<p align="center">
  <img src="docs/assets/banner.svg" alt="folio — a Go + Vue 3 self-hosted knowledge site" width="100%">
</p>

<h1 align="center">Folio</h1>

<p align="center">
  <a href="https://github.com/qweijiaq/folio/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/qweijiaq/folio/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://go.dev/"><img alt="Go" src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&amp;logoColor=white"></a>
  <a href="https://vuejs.org/"><img alt="Vue" src="https://img.shields.io/badge/Vue-3-42b883?logo=vuedotjs&amp;logoColor=white"></a>
  <a href="https://www.docker.com/"><img alt="Docker" src="https://img.shields.io/badge/Docker-ready-2496ED?logo=docker&amp;logoColor=white"></a>
  <a href="LICENSE"><img alt="license" src="https://img.shields.io/badge/License-MIT-yellow.svg"></a>
</p>

<p align="center">
  <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a> · <a href="DEPLOY.md">Deploy guide</a>
</p>

**Folio is a self-hosted personal knowledge site built with Go and Vue 3.** Blog posts, a documentation tree, comments, RSS/SEO and bring-your-own-key AI question answering live in one deployable stack, on SQLite or MySQL, with or without Docker.

## Run the Linux release

Download the Linux amd64 archive and its matching `.sha256` file from [GitHub Releases](https://github.com/qweijiaq/folio/releases/latest). Set `version` to the tag you downloaded. The archive includes the Go binary and the compiled Vue app.

```bash
version=v0.1.0
name=folio-$version-linux-amd64
sha256sum -c "$name.tar.gz.sha256"
tar -xzf "$name.tar.gz"
cd "$name"
FOLIO_NO_ENV=1 FOLIO_DEMO=1 FOLIO_DB_DRIVER=memory FOLIO_ADDR=127.0.0.1:8080 FOLIO_WEB=./web/dist ./folio
```

Open <http://127.0.0.1:8080>. This local demo uses an in-memory database. For persistent use, keep `FOLIO_WEB=./web/dist`, disable demo mode and configure the database, secret and initial administrator as described in [DEPLOY.md](DEPLOY.md).

## Run from source

Install Go 1.26, Node.js 22 and npm.

```bash
git clone https://github.com/qweijiaq/folio.git
cd folio
./scripts/dev-mock.sh
```

Open <http://localhost:5173> and sign in with the demo account `weijia / folio1234`. Mock mode seeds demo data on every start and clears it on stop.

## Screenshots

| Home | Article list |
| --- | --- |
| ![Home](web/public/about/home.jpg) | ![Articles](web/public/about/articles.jpg) |

| Documentation tree | Reading view |
| --- | --- |
| ![Documentation](web/public/about/docs.jpg) | ![Reading view](web/public/about/article.jpg) |

## What it does

- **One admin for posts and docs**: articles and documentation share users, comments, favourites, search, notifications and the admin console.
- **Reading** — adjust type size and line width. The tag filter collapses to fit the screen.
- **Real interaction**: two-level comments, comment likes, content likes, favourites, text messages, in-app notifications.
- **Knowledge-base features**: documentation tree, private subtrees with existing access grants, wiki links and backlinks, version diffs, scheduled publishing.
- **Writing** — preview Markdown, insert examples from the syntax guide, and schedule publication. Articles support footnotes, mobile author notes, Mermaid diagrams, KaTeX formulas, filtered HTML and highlighted code lines.
- **Section links** — use `[[Title#Section|Label]]` to link to a heading by name. Legacy numbered anchors still resolve by position.
- **AI Q&A with your own key**: chunked retrieval over your own content, site-grounded answers, follow-up turns, streaming answers, cited sources.
- **Fast by default**: Go-rendered home shell, gzip and immutable caching, route-split CSS, scroll restoration.
- **SEO and syndication**: RSS 2.0, sitemap.xml, robots.txt, server-injected OG and JSON-LD share metadata for every section.
- **Three themes** — light, dark and paper. The interface supports keyboard navigation and reduced motion.

The main menu links to articles and documentation. Public projects appear below the knowledge base on the homepage. Find series under Articles and AI answers under Search. Authors can import Markdown or ZIP files in the editor and manage drafts and published work in Content Management. RSS is in the footer.

Personal Space groups favourites and history under My Reading. Login sessions and API tokens can be revoked separately under Security. In the admin console, Content Management includes categories, series and existing reading grants. File Management lists images and article attachments. Manage invitations and registration from Users. Super admins can find system status under Site Settings. Other admins retain direct access to system status.

Existing FAQ entries migrate to documents on startup with their IDs, visibility and history intact. Only staff can create API tokens. Readers can list and revoke existing tokens. New content is limited to articles and documents. Email subscriptions and new access requests are closed. Old unsubscribe links and existing document permissions still work.

## Three ways to run it

| Mode | Database | Redis | When | Command |
| --- | --- | --- | --- | --- |
| Mock | in-process memory | not needed | try it from source | `./scripts/dev-mock.sh` |
| SQLite | file | optional | daily development, single machine | `./dev.sh` |
| MySQL + Redis | Docker containers | Docker container | close to production | `docker compose up -d --build` |

Docker, in full:

```bash
cp .env.example .env
# set FOLIO_SECRET to at least 32 characters; on a first deploy also set
# FOLIO_ADMIN_USERNAME / FOLIO_ADMIN_PASSWORD
docker compose up -d --build
```

The site is then at <http://localhost:8080>; MySQL and Redis stay bound to localhost. Compose refuses to start without `FOLIO_SECRET` — there is no weak default key. Running from a bare server (DNS, security groups, Caddy, SMTP, object storage, monitoring, backups) is covered in [DEPLOY.md](DEPLOY.md).

## Stack

| Layer | Choice |
| --- | --- |
| Backend | Go 1.26 · Gin · GORM |
| Database | SQLite (default) / MySQL 8.4 |
| Cache | Redis 7 (optional) |
| Image storage | local disk (default) / Qiniu object storage (optional) |
| Auth | password, email code, optional QQ login; optional captcha; JWT (30 days) + optional Redis deny-list |
| Frontend | Vue 3 · Vite · Vue Router |
| Visuals | SVG illustrations, ink landscapes and CSS design tokens |
| Rendering | markdown-it + highlight.js, KaTeX, Mermaid and DOMPurify |
| Realtime | WebSocket (gorilla/websocket) with 10-second polling as a fallback |
| SEO | RSS 2.0, sitemap.xml, robots.txt, OG / JSON-LD |
| Styling | plain CSS, light and dark themes, responsive |

## Layout

```
server/        Go: Gin handlers, GORM models, auth, AI retrieval, object storage
web/           Vue 3 + Vite app; built assets are served by the Go binary
docs/          design notes and documentation
scripts/       dev-mock.sh, dev-mysql.sh, build helpers
DEPLOY.md      deployment on a real server, step by step
```

## License

MIT. See [LICENSE](LICENSE).
