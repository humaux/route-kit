# Glossary

| Term | Context | Meaning |
|---|---|---|
| Action | Routing | What a client does after a rule matches: `DIRECT`, `PROXY`, `REJECT`. |
| Rule | Routing | One matcher (exact, suffix, keyword, CIDR, or port) belonging to a set, with an action. |
| Set | Routing | A named group of rules: `private`, `webrtc-guard`, `ai-block`, `ai`, `ai-ip`, `reject`, `proxy`, `direct`, `cn-ip`. |
| First match | Routing | Rules are evaluated in order; the first matching rule decides. Unmatched traffic takes the final action. |
| Final action | Routing | The action for traffic no rule matched. `PROXY` in route-kit. |
| Egress | Posture | The public address a connection leaves through, observed via the proxy. |
| Egress zone | Posture | IANA timezone of the egress, agreed by at least two independent sources. |
| Posture | Posture | Device settings that should match the egress: system timezone, automatic timezone, location services. |
| Plan | Posture | Ordered steps that would bring posture in line with the egress. Data only; nothing is changed until `apply`. |
| Backup | Posture | Original values captured before `apply`, used by `restore`. |
| Layer | Claude clean | One of the three cleanup tiers: `low` (regenerable), `medium` (records), `high` (identity and login). `all` means all three. |
| Backup batch | Claude clean | A timestamped directory created by an older version. The high layer can delete verified batches. Current cleanup deletes directly and has no `restore` or `purge-backup`. |
| Guided step | Claude clean | A step the program cannot perform and prints for the user to carry out by hand, such as clearing a browser's site data; never reported as done. |
