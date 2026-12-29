# Security policy

Français : [SECURITY.fr.md](SECURITY.fr.md)

## Reporting

Use GitHub's private vulnerability reporting on this repository. Never open a
public issue for a security flaw.

## Scope

**The Blizzard client secret.** The tool reads it from the environment and only
sends it to the Battle.net authentication service. Finding it in a character
sheet, an error message or the cache is a defect.

**Reading files from elsewhere.** Models and tables may be downloaded. A
malformed file that does anything but fail cleanly is a defect, and so is a write
outside the cache or the requested output.

## Out of scope

- The availability and content of wago.tools and of Blizzard's API.
- A `.json` sheet edited by hand by the person running the tool.
