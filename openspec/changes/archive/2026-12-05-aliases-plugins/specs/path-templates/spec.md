## MODIFIED Requirements

### Requirement: Template syntax
A template SHALL be literal text with zero or more expressions, each written `{<variable>}` or `{<variable>|<filter>|<filter>...}`. A filter SHALL be written as its name, or, for a filter that takes an argument, as its name followed by the argument between parentheses, `codename(3)`; the argument SHALL be a decimal integer. Whitespace around the variable and filter names, and around the argument inside the parentheses, SHALL be ignored. An expression SHALL be replaced by the variable's value with the filters applied from left to right; literal text SHALL be copied unchanged. `{{` SHALL be a literal `{` and `}}` a literal `}`. A template SHALL be read from left to right, so that in `{{{name}}}` the first two braces are a literal `{`, `{name}` is an expression, and the last two braces are a literal `}`.

A template SHALL be invalid when it contains a `{` with no closing `}`, a `}` with no opening `{`, an expression with no variable name, an empty filter name, a variable that is not available where the template is used, a filter that does not exist, an argument given to a filter that takes none, or an argument that is not a decimal integer or is outside the range its filter accepts. A configuration key holding an invalid template has an invalid value (see the `config-layers` capability): every command that reads the configuration SHALL fail with exit code 1 and a message naming the key, the file or environment variable that set it, and the offending part of the template.

#### Scenario: Filters applied in order
- **WHEN** `worktree_path` is `{repo_parent}/{branch|sanitize|lower}` and the branch is `Feature/ABC`
- **THEN** the last component of the path is `feature-abc`

#### Scenario: Whitespace inside an expression
- **WHEN** `worktree_path` is `{repo_parent}/{ name | sanitize }`
- **THEN** it renders exactly as `{repo_parent}/{name|sanitize}`

#### Scenario: Literal braces
- **WHEN** `worktree_path` is `{repo_parent}/{{x}}-{name}` and the user runs `wt create feat` in a repository whose main worktree is `/src/repo`
- **THEN** the new worktree's path is `/src/{x}-feat`

#### Scenario: Literal brace around an expression
- **WHEN** `worktree_path` is `{repo_parent}/{{{name}}}` and the user runs `wt create feat` in a repository whose main worktree is `/src/repo`
- **THEN** the new worktree's path is `/src/{feat}`

#### Scenario: Unknown variable
- **WHEN** the user file sets `worktree_path = "{repo_parent}/{nope}"` and the user runs `wt list`
- **THEN** stderr names `worktree_path`, the user file and `nope`
- **AND** the exit code is 1

#### Scenario: Unknown filter
- **WHEN** `.wt.toml` sets `worktree_path = "{repo_parent}/{name|upper}"`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `worktree_path`, `.wt.toml` and `upper`

#### Scenario: Unclosed brace
- **WHEN** `WT_WORKTREE_PATH` is `{repo_parent/x`
- **THEN** every command that reads the configuration fails with exit code 1
- **AND** stderr names `WT_WORKTREE_PATH`

#### Scenario: Lone closing brace after a literal one
- **WHEN** `worktree_path` is `{repo_parent}/x}}}`
- **THEN** `wt config list` fails with exit code 1
- **AND** stderr names `worktree_path`


#### Scenario: Argument of a filter
- **WHEN** `worktree_path` is `{repo_parent}/{ branch | codename( 1 ) }` and the user runs `wt create feat`
- **THEN** it renders exactly as `{repo_parent}/{branch|codename(1)}`

#### Scenario: Argument to a filter that takes none
- **WHEN** the user file sets `worktree_path = "{repo_parent}/{name|sanitize(2)}"` and the user runs `wt list`
- **THEN** stderr names `worktree_path`, the user file and `sanitize(2)`
- **AND** the exit code is 1

## ADDED Requirements

### Requirement: hash_port filter
`hash_port` SHALL turn any text into a TCP port number from 10000 to 19999, written in decimal, the same for the same text on every operating system and in every version of `wt`. The number SHALL be 10000 plus the remainder of dividing by 10000 the 32-bit FNV-1a hash of the text's UTF-8 bytes: starting from the offset basis 2166136261, for each byte, the hash is XORed with the byte and then multiplied by the prime 16777619, modulo 2^32. `hash_port` SHALL take no argument.

| Input | Output |
|---|---|
| `feat` | `15681` |
| `main` | `13592` |
| `feature/x` | `12842` |
| (empty) | `16261` |

#### Scenario: Port of a branch
- **WHEN** `hooks.post-create` is `["echo {branch|hash_port} > port.txt"]` and the user runs `wt create feat`
- **THEN** `port.txt` in the new worktree contains `15681`

#### Scenario: Same port on every OS
- **WHEN** on macOS, Windows or Linux `worktree_path` is `{repo_parent}/{name}-{branch|hash_port}` and the user runs `wt create feat`
- **THEN** the last component of the new worktree's path is `feat-15681`

### Requirement: codename filter
`codename(n)` SHALL turn any text into a name of `n` words, `n` from 1 to 8, joined with `-`: `n - 1` words of the adjectives list followed by one word of the nouns list, both below. `codename` without an argument SHALL be `codename(2)`. The words SHALL be chosen from the SHA-256 digest of the text's UTF-8 bytes, a sequence of 32 bytes numbered from 0: the word at position `i`, counted from 0, SHALL be the word whose index is byte `i` of the digest, an adjective for every position but the last and a noun for the last. When an adjective was already chosen at an earlier position, the next adjective of the list, wrapping from the last to the first, that was not chosen SHALL be taken instead. The result SHALL be the same for the same text on every operating system and in every version of `wt` with the same major version; it is made only of lowercase ASCII letters and `-`, so it needs no `sanitize`.

| Input | `codename(1)` | `codename(2)` | `codename(3)` |
|---|---|---|---|
| `feat` | `narwhal` | `pink-gorilla` | `pink-good-oyster` |
| `main` | `bee` | `brassy-ibis` | `brassy-ideal-dunnock` |
| `feature/x` | `cat` | `cosmic-kookaburra` | `cosmic-lively-cobra` |

The adjectives, by index:

| Indexes | Words |
|---|---|
| 0-15 | able agile airy amber ample amused apt arid ashen avid azure balmy bold brassy brave breezy |
| 16-31 | bright brisk broad bronze bubbly busy calm candid cheery chilly civil clean clear clever cloudy cobalt |
| 32-47 | coral cosmic cozy crimson crisp curly dapper daring deep deft dewy dizzy double dreamy dusky dusty |
| 48-63 | eager early earthy easy elated elder empty epic equal even exact fabled fair faithful fancy fast |
| 64-79 | fearless feisty fervent festive fierce fine firm fleet fluffy flying foggy fond frank free fresh frosty |
| 80-95 | frugal funny fuzzy genial gentle giant giddy gifted glad gleaming glossy golden good grand grassy great |
| 96-111 | green gusty happy hardy hasty hazy hearty heavy hidden honest hopeful humble hushed icy ideal idle |
| 112-127 | jade jaunty jolly jovial joyful keen kind lavish lazy leafy light lilac limber lively lofty loyal |
| 128-143 | lucid lucky lunar lush magic major mellow merry mighty mild minty mirthful misty modest mossy nifty |
| 144-159 | nimble nippy noble ochre odd olive open orange patient peaceful perky pink placid plain plucky plush |
| 160-175 | polar polite precise prime proud pure quaint quick quiet radiant rapid rare ready regal rich rosy |
| 176-191 | round rowdy royal ruby rugged rustic sandy savvy scarlet secret serene shady shaggy sharp shiny silent |
| 192-207 | silky silver simple sleek sleepy slim sly smart smooth snowy snug soft solar solid sonic speedy |
| 208-223 | spicy spry steady still stoic stormy sturdy sublime sunlit sunny super supple sure swift tall tame |
| 224-239 | tawny tender tidal tidy tiny topaz tranquil true trusty upbeat urban valiant vast velvet verdant vernal |
| 240-255 | vivid wacky warm wavy wild windy winged wise witty wooden woolly young zany zealous zesty zippy |

The nouns, by index:

| Indexes | Words |
|---|---|
| 0-15 | aardvark albatross alpaca anchovy antelope armadillo axolotl badger barracuda bat beagle bear beaver bee beetle bison |
| 16-31 | bittern blackbird bluebird boar bobcat bream buffalo bulldog bunny butterfly buzzard camel canary capybara caracal caribou |
| 32-47 | cassowary cat catfish chameleon cheetah chicken chinchilla chipmunk cicada clam coati cobra cockatoo condor cormorant cougar |
| 48-63 | coyote crab crane cricket crow cuckoo curlew deer dingo dolphin donkey dormouse dove dragonfly duck dugong |
| 64-79 | dunnock eagle eel egret elephant elk emu ermine falcon ferret finch firefly flamingo flounder fox frog |
| 80-95 | gannet gazelle gecko gerbil gharial gibbon giraffe gnu goat goldfinch goose gopher gorilla grebe grouse gull |
| 96-111 | guppy hamster hare hawk hedgehog heron herring hippo hoopoe hornet horse hound hummingbird ibex ibis iguana |
| 112-127 | impala jackal jackdaw jaguar jay jellyfish kangaroo kestrel kingfisher kite kiwi koala koi kookaburra kudu ladybug |
| 128-143 | lamprey lark lemur leopard lion lizard llama lobster loris lynx macaw magpie mallard manatee mandrill mantis |
| 144-159 | marlin marmot marten meerkat mink mole mongoose moose moth mouse mule narwhal newt nightingale numbat ocelot |
| 160-175 | octopus okapi opossum orca oriole osprey ostrich otter owl ox oyster panda pangolin panther parrot partridge |
| 176-191 | peacock pelican penguin pheasant pigeon pike platypus pony porcupine possum puffin puma python quail quetzal quokka |
| 192-207 | rabbit raccoon ram raven reindeer robin rooster salamander salmon sandpiper sardine scorpion seahorse seal serval shark |
| 208-223 | sheep shrew shrimp siskin skunk sloth snail snake sparrow spider squid squirrel stag starfish stingray stoat |
| 224-239 | stork swallow swan tapir tarsier termite tern tiger toad tortoise toucan trout tuna turkey turtle viper |
| 240-255 | vole vulture wagtail wallaby walrus warbler wasp weasel whale wildcat wolf wombat woodpecker wren yak zebra |

#### Scenario: Codename of a branch
- **WHEN** `worktree_path` is `{repo_parent}/{repo}.worktrees/{branch|codename(2)}` and the user runs `wt create feat` in a repository whose main worktree is `/src/repo`
- **THEN** the new worktree's path is `/src/repo.worktrees/pink-gorilla`

#### Scenario: Default number of words
- **WHEN** `hooks.post-create` is `["echo {branch|codename} > name.txt"]` and the user runs `wt create feat`
- **THEN** `name.txt` in the new worktree contains `pink-gorilla`

#### Scenario: Number of words out of range
- **WHEN** the user file sets `worktree_path = "{repo_parent}/{name|codename(9)}"` and the user runs `wt list`
- **THEN** stderr names `worktree_path`, the user file and `codename(9)`
- **AND** the exit code is 1
