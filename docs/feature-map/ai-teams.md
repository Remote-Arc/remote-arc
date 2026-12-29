# Arc's friends feature map

Friends are helpers that Arc hands work to: each has a name, a picture, one thing it is good at, instructions, a model and what it may use. The code and the API call them employees; people see "friends" (伙伴). Design: `docs/design/arc-friends/README.md`.

## Entry and user journey

Arc's menu → Friends, `/dashboard/agent/teams`. A signed-in account is required; model availability, current resource permissions and the account's shared Arc usage are checked independently.

1. Add a ready friend with one press, make one in the editor, or describe the help needed and Arc adds one. Saving starts no inference, and a new friend can use no app or computer.
2. The card says what a friend did last, or does now, and opens that chat. "Work with them" starts a new chat that names them.
3. In any Arc chat, type `@` and choose a friend. Arc hands them the work, and each answers in that chat under its own name and picture. Arc does not call a friend who was not named.
4. Edit or remove a friend from its menu. Removing keeps the chats.
5. In Arc Chat, ask for a new friend. A clear request adds them at once with no resource access; asking for a preview shows a card to add or edit.

Teams saved before there were friends are folded away at the bottom of the page. They work as before and can be changed or removed; the page makes no new ones. `/dashboard/agent/teams?room=<id>` still shows an old team conversation, read only, and `/dashboard/connect/settings?section=teammates` goes to the page.

The phone app has the same friends under Friends in its side menu (`apps/mobile/src/app/more/friends.tsx`, `more/friend/[id].tsx`). There a friend's picture, name, what it is good at and how it works can be changed; its model, apps, computers and skills are set on the Dashboard and are kept as they are.

## Hidden delegation

Arc and friends hand work on only within authenticated authority. Cross-team work requires the originating friend's explicit team allowance. Files, tools and skills cannot grant resources. Revoked authority narrows queued work. Replies and failure states return once to the originating chat; no additional summarization-model call or goal-completion certification is implied.

A report is one message. It says where in its text each friend speaks, and the apps show each part as that friend's own message (`packages/app-client/src/arc-friend-messages.ts`); an older app shows it whole.

## Verification and limits

Automated tests exercise the real API and runtime with scripted models: ownership and request-origin checks, profiles and their versions, pictures, what a friend did last, peer handoffs, restart/idempotency, scope revocation, shared funded runs, hidden dispatch, reports and pagination. Browser checks cover English/Chinese, light/dark and desktop/mobile. No real emails, account writes, payments or paid-model calls are used.

One active run per room; cross-room execution respects plan concurrency. Idle friends do not infer. This is tested with scripted models and isolated browser fixtures, not live models.
