# figurine-wow

Français : [README.fr.md](README.fr.md)

[![CI](https://github.com/sprimault/figurine-wow/actions/workflows/ci.yml/badge.svg)](https://github.com/sprimault/figurine-wow/actions/workflows/ci.yml)

From the name of a World of Warcraft character to a closed STL, ready to slice.
Retail, Classic and Forever, in a single executable: no Blender, no model viewer,
no mesh repair tool.

Apache 2.0 — [`LICENSE`](LICENSE), and [`THIRD-PARTY-NOTICES`](THIRD-PARTY-NOTICES)
for what the binary incorporates.

> [!IMPORTANT]
> This project is neither affiliated with nor endorsed by Blizzard Entertainment.
> It contains no game file. The models it reads belong to Blizzard: keep a
> figurine for yourself, do not sell it and do not share its mesh.

## Status

**The chain runs end to end on Retail and Forever**: API, installation reading,
pose, dressing and a closed STL. It also remains covered by tests on fabricated
files.

Classic, Era and Anniversary remain to be tried, as do the wago.tools fallback
for a model the launcher did not download, the left shoulder when it differs
from the right — and printing itself. The first step of the
[roadmap](ROADMAP.md) (French) is therefore not closed.

## Usage

Blizzard's API requires a free client, created at <https://develop.battle.net>.
The tool reads it from the environment:

```console
$ export BLIZZARD_CLIENT_ID=...
$ export BLIZZARD_CLIENT_SECRET=...

$ figurine-wow -jeu retail  "Name-Realm"
$ figurine-wow -jeu forever "First Last"
```

Both variables can also live in a `.env` file in the current directory, one
`NAME=value` line each, which `.gitignore` leaves out:

```ini
BLIZZARD_CLIENT_ID=...
BLIZZARD_CLIENT_SECRET=...
```

A variable already set in the environment wins over the file. The secret never
goes on the command line: it would show up in the process list and in the shell
history.

Two files come out, in `characters/`, which the tool creates as needed: the
character sheet (`.json`) and the mesh (`.stl`). The sheet can be edited by hand
and reused without calling the API again, with
`-depuis characters/character.json`.

`-apercu` adds a third one: a PNG sheet putting the assembled model and the
solid that gets printed side by side, from four angles — front, both profiles,
back. What printing costs in detail reads off it without opening a slicer. It
shows geometry alone, no colour and no texture.

`-page` shows those same two sides, but as something you handle: the tool opens
a server on a local address, prints its URL and waits for `Ctrl+C`. The page
rotates, zooms and pans both at once, at the same angle. It listens on
`127.0.0.1` only.

It shows the game's textures on equipment, on the pet and on the body. **The
character's skin exists nowhere as such**: the game assembles it from skin tone,
face, hair and one layer per worn piece, and the tool redoes that assembly.

Pieces with no model of their own — chest, legs, boots, gloves — are painted on
the body, in the order the game stacks them. One gap remains, which the log
names: layers using a blend mode that is not handled, a tone or a face, are left
out, the body keeping its skin tone.

The game's model is smooth: the rivet, the plate seam and the grain of leather
are painted, not sculpted. The tool engraves them, sinking the surface where the
image is darker than its surroundings — a seam goes in, a flat shade stays flat
whatever its tone. The engraving only removes matter, so it adds no support to
place.

**Anything finer than a grid cell does not make it.** On a fifteen-centimetre
figurine a texture pixel covers two to a hundred times less than a cell: rivets
vanish, the scale of the plates remains. Depth also decides what shows at all:
below a millimetre the relief varies by less than a cell and the figurine comes
out smooth. `-relief` sets it. A piece thinner than the hollow is not pierced —
minimum thickness is applied after the engraving — but it loses its shape, and
going past it is reported.

The client is only needed to read the character: `-depuis` replays the whole
chain without it and without network. It is tied to no game account, and gives
access to any character the API publishes — not only your own.

| Option | Default | Purpose |
|---|---|---|
| `-jeu` | `retail` | game: `retail`, `classic` (progression), `era`, `anniversary`, `forever` |
| `-region` | `eu` | `eu`, `us`, `kr`, `tw` |
| `-hauteur` | `150` | body height in mm, helmet and weapons on top |
| `-epaisseur` | `1.5` | minimum wall thickness in mm |
| `-resolution` | `0.3` | mesh resolution in mm |
| `-relief` | `1.2` | depth of the engraving taken from the textures, in mm; `0` for a smooth surface |
| `-sans-armes` | | empty hands |
| `-sans-casque` | | drop the helmet, and give the skull back what it hid |
| `-sans-cape` | | drop the cloak |
| `-sans-familier` | | leave out the hunter's pet |
| `-apercu` | | also write a PNG comparing the model and the solid |
| `-page` | | open a local page where both turn together |
| `-installation` | `auto` | World of Warcraft folder; `""` to do without it |
| `-sortie` | `characters/` | STL file to write |
| `-depuis` | | reuse a saved character sheet |

The three silhouette options are recorded in the sheet, under the keys
`sans_casque`, `sans_cape` and `sans_armes`: the API nowhere publishes that a
player hides their helmet, so the answer comes from you — and once given, it is
read back with the sheet instead of being asked again. They can also be written
there by hand.

The sheet also accepts `race_de_repli`. An edition that adds a race gives it a
body of its own, but items only carry a model for the original races: a helmet
then vanishes, and the tool names the races that do have one. Putting one of
them under this key makes the character borrow its models, which is reported for
every piece concerned.

`figurine-wow version` prints the installed version. Messages are in French.

### What the tool reads from the network

- **Blizzard's API**, for the character's appearance;
- **[wago.tools](https://wago.tools)**, for the game tables, and for models
  missing from the local installation. Everything is cached, per game version.

## Limits

- A detail cut out of a texture's transparency is not carried over: an opening
  would be missing where the figurine comes out solid. What is painted is
  engraved. The facets are curved from the model's normals before printing: a
  game character holds thirteen thousand triangles and would otherwise come out
  carved with a knife.
- Surfaces are inflated by half the wall thickness, 0.75 mm by default: this is
  what gives capes and hair a body.
- Internal hollows are closed again, and the slicer no longer fills them with
  supports that cannot be removed. Only those whose entrance is narrower than
  the sealing radius are: a creature's body, wide open under the belly, stays
  hollow where a character comes out solid. Reentrant angles gain a fillet.
- When a game edition does not publish detailed appearance, face and hair are the
  default ones, and the tool says so.
- Worgen and dracthyr come out in their non-human form.

## Building

```
make build     # binary in .tmp/
make test
make lint
```

Go is all it takes, the module has no dependency. See
[`docs/construction.md`](docs/construction.md) (French).

## Further reading

- [`docs/conception.md`](docs/conception.md) — the whole chain, and what each
  choice rules out (French)
- [`docs/go.md`](docs/go.md) — code conventions and test doctrine (French)
- [`ROADMAP.md`](ROADMAP.md) — the steps, and what is out of scope (French)
- [`CONTRIBUTING.md`](CONTRIBUTING.md) — what a contribution is judged against

The dressing rules — the mapping between equipment and model sections, the order
in which pieces overlap, and the sections shown by default — come from
[wow.export](https://github.com/Kruithne/wow.export), under the MIT license.
