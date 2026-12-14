---
name: assess-user-impact
description: Make sure a change only helps the people who use the product before you build or merge it. List every effect on what they see, do, wait for or pay, keep what they see the same and prove it, and bring every trade-off to the person who decides. Use this for any performance, scaling, cost, cleanup, retention, caching, polling, limit or infrastructure change, when reviewing one, and whenever a change might alter what users notice, even if nobody mentioned users.
---

# Assess user impact

A change made for speed, cost or scale should be invisible to users, or better
for them. The common failure is a quiet trade-off: a refresh made slower, a
history made shorter, a count made approximate or a limit made stricter, shipped
because it was the easy way to get the gain. Find every effect first, keep what
users see the same wherever another design allows it, prove it, and let the
person who owns the product decide each trade-off that remains.

## When to use

- Performance, capacity, cost, storage, retention, cleanup, caching, polling,
  batching, rate limits, quotas and infrastructure changes.
- Reviewing such a change, including your own, before it merges.
- Any change where you are not sure whether users would notice.

## Steps

1. **State the gain.** Write one sentence on what the change improves (speed,
   cost, capacity, reliability) and how you will measure it.

2. **List every surface the change touches.** Search for every reader and
   writer of each table, field, endpoint, setting and job you change. For each,
   note what a person gets from it:

   | Surface | Examples |
   | --- | --- |
   | What they see | Numbers, lists, history, status, charts, freshness |
   | What they can do | Limits, quotas, permissions, retries, defaults |
   | What they wait for | Latency, refresh intervals, queue time |
   | What they pay or are counted for | Usage counters, billing, credits |
   | Their data | Retention, deletion, export, backups |
   | How it fails | Errors, messages, partial results |

   Include every client (web, phone, desktop, extension, public API, AI
   clients), and staff views such as admin and support pages, exports and email.

3. **Classify each effect.**

   | Class | Meaning | Next |
   | --- | --- | --- |
   | None | Nobody can tell | Prove it in step 5 |
   | Gain only | Faster, cheaper or more reliable, and nothing is lost | Prove the nothing-lost part in step 5 |
   | Trade-off | Something becomes worse or different for someone | Look for a better design in step 4, then step 6 |

   "Only staff see it" and "only a few heavy users hit it" are still
   trade-offs. Say who is affected.

4. **Choose the design with the least impact.** Before you accept a trade-off,
   look for a design that gets the same gain without it:

   - Change where the data comes from, not what is shown: summary tables,
     caches and batched reads that return the same output.
   - Make each request cheaper instead of making requests rarer. Keep refresh
     rates, limits, defaults and retention as they are.
   - Check first, write after: read every check before changing any state, so
     a rejected request is counted and charged exactly as before.
   - Keep the old path as a fallback while the new source has no data yet, for
     example a cold cache, a restarted process or a missing migration.
   - Move old data to cheaper storage instead of deleting what users can see.
   - Keep it reversible, and write down how to go back.

5. **Prove it.** For effects classed as none or gain only:

   - Run the old and the new code on the same inputs, and compare the outputs
     field by field. Cover every branch: each rejection and error, counts and
     charges, empty and very large inputs, and concurrent requests. Make the
     test fail on any difference.
   - Measure the gain you claim before and after (requests, rows read, latency
     or bytes), and label each number measured or estimated.

6. **Bring each trade-off to the person who decides, before you build it.**
   Say who is affected, what changes for them, how often, the gain, the
   designs you tried instead and why they fall short, and how to undo it. Build
   the parts that have no trade-off. Wait for a decision on the rest.

7. **Finish.** Follow `verify-and-report`, and include the report below.

## Stop and ask when

- Any effect is a trade-off, including one that only staff or a few users
  would notice.
- You cannot tell whether users would notice, because a reader is unknown or
  untested.
- The change touches billing, quotas, limits, retention, deletion, defaults or
  notifications.
- The change would reverse an earlier decision by the person who owns the
  product.

## Common mistakes

| Tempting move | Why it fails | Do this instead |
| --- | --- | --- |
| Refresh less often to cut load | Users see older data | Make each refresh cheaper |
| Shorten retention to save space | Users lose history they could see | Move old rows to cheaper storage, or keep the summaries users see |
| Swap exact numbers for sampled ones | Counts people rely on drift | Keep exact data for counts, use samples only for trends, and say so |
| Merge checks and the usage write into one transaction | A rejected request is counted differently | Read every check, then write once they pass |
| "Only admins will see it" | Still a trade-off | List it and ask |
| Claim "no user impact" from reading the code | Not proven | Compare old and new outputs on every branch |
| Report the gain as a guess | Nobody can check it | Measure before and after, or label it an estimate |

## Report

```markdown
Gain: <what improves, for whom, measured or estimated>
Effects on users:
| Surface | Before | After | Class | Evidence |
Least-impact choices: <what you did to avoid each trade-off>
Proof: <old-versus-new comparisons run, and results>
Needs a decision: <each trade-off: who, what changes, gain, alternatives, undo>, or "None"
Not checked: <what you could not verify>
```
