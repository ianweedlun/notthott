# Capabilities

Every row answers a class of visitor questions. `not-yet` rows name the
capability, not the design — the design arrives with the card that ships it.
No card ids yet: ids come with real work, never with wishes.

The gate discipline from the founding intent applies: a gate exists where a
visitor-facing claim needs enforcing, and only there. No count is promised
up front; the shipped rows decide.

| capability | status | the visitor question it answers |
|---|---|---|
| item page | shipped | What is this item — stats, source, and where the number came from? `/item/<id>/` |
| spell & recipe page | shipped | What does this do, who learns it, and what does crafting it cost? `/spell/<id>/` |
| quest page | shipped | What starts this quest, what does it want, what does it pay? `/quest/<id>/` |
| NPC & vendor page | shipped | Who is this, what do they sell, and at what price? `/npc/<id>/` |
| search & suggest | shipped | I half-remember a name — take me there. `/search/?q=` |
| ask & chat (no model) | shipped | Ask in plain words, get the page that answers it — a menu, never a guess. `/ask/?q=` |
| market pages | not-yet | What is this worth on my house right now, and how old is that answer? |
| character & professions view | not-yet | Given my character, what can I make and what pays? |
| character state view | shipped | Given my exported character state, what did I capture — gear, bags, professions, reputation — with names joined from the KB? `/character/` |
| timeline | not-yet | What changed between builds — what did the hotfix touch? |

Nothing here is chat-only. A capability ships when a visitor with no agent
and no context can reach the answer at a URL.
