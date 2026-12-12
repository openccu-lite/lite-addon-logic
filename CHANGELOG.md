# Changelog

## [Unreleased]

- **Fixed: the assistant could stop answering for good** until the addon was restarted: when the page asked for a
  conversation at the same moment as another request looked the conversations up, both waited for each other.
- **The lists fit narrow windows:** the program and variable lists leave out columns instead of scrolling sideways
  (the description first, then the last run or the last write, the marks, …); on a phone every row is a card of two
  lines - a program's name with its switch, then what triggers it, its next run and its marks; a variable's name and
  value, then its type and its buttons. The column filters are behind a button beside the search, and a click anywhere on a row
  opens the program or the variable. The schedule and the alarm messages leave out *That is*, *Last time*, the
  description and the first time when the window is narrow.
- **A system variable assigned to a channel**, as on the CCU: *Assigned channel* in the variable's dialog, a column
  **Channel** in the list; a device helper's variables count as assigned to its channel. The import takes the CCU's
  assignment over (also when only the channel's list holds it) and says so in the report. Other software reads it as
  `LOGIC_CHANNEL` on the variable's device; for the system's Control it is written into the metadata
  (`meta.logic.channel`). On the first start of this version the interface sends one `updateDevice` per assigned
  variable.
- **Logic manages the devices too:** the catalogue lists it under *Device management*, and its description names it; no
  separate addon is needed for teaching in, settings, direct links, exchanging, deleting or the device firmware.
- **Devices** (de: *Geräte*), a new area: every device of every interface in one list with its picture, room,
  function and state in the WebUI's words, a search, filters (inbox, service messages, update available) and the
  grouping by room; a device's page with its settings in the WebUI's forms - every value checked before it is
  transmitted, the channels one after the other with the progress shown -, the blind calibration, its name, room and
  function with *Undo*, and its direct links. New devices wait in the inbox to be named, with an optional function
  test - only devices taught in since the addon was installed, never the ones that were there already; the system's
  rooms and functions have a place of their own, *Rooms and functions*, and are assigned to many devices at once in
  the list. The device pictures are the system's, shown cut out in both themes - dark lines in light, light lines in
  dark. The *Expert view* button above the list and on a device's page shows the technical side. A device's row marks a device helper and the system variables
  assigned to its channels; its page lists them with their values, and the programs that use the device.
- **Teach-in, delete and exchange devices** in the Devices area: *Teach-in devices* opens the WebUI's dialog with a
  section per radio type and its own teach-in mode each; Homematic IP takes the codes from the stickers - typed,
  pasted, from a photo of the QR code or, over HTTPS, scanned live one after the other - and says with the system's
  explanation why a device was not taught in; a Homematic device with another security key asks for it; the wired
  search. The devices found are named in the dialog, like in the inbox. *⋯* on a device's page deletes it with the
  WebUI's options, or, when it cannot be reached, later automatically (cancellable on its page) or from the system
  only; before the click the dialog names its direct links and the programs, system variables and device helpers of
  Logic that use it. A Homematic device takes the place of a broken one of its type with *Exchange*.
- **Device firmware and heating groups:** the tab *Firmware* of *Devices* lists every device's firmware in plain
  words, with the version the system offers or a newer one at eQ-3; the selected devices are updated one after
  another, never two at once, waiting while the radio is busy, also with the page closed. The place *Groups* creates, edits and
  deletes the heating groups of Homematic and Homematic IP thermostats; a group's week programme is set on its device
  page, like a thermostat's.
- The addon now asks for the API scopes `rpc:admin` (was `rpc:configure`, which it includes) and `system:read`:
  teaching out, exchanging and the device firmware need the first, the pairing attempts, the downloaded firmware and
  the heating groups the second.
- **One pause between the radio's write commands for everything**: direct links, device settings and the function
  test take turns per interface, and a program's write keeps the same pause after them.
- The package carries `THIRD_PARTY_NOTICES`: every Go module and npm package in it, with its licence.
- **A daemon that hangs is restarted**: the addon asks the system for a watchdog of a minute and says it is alive
  every half minute, each time only after its programs' engine answered (openccu-lite 2.1.0-dev.0 and later).
- **The daemon reaches the system's API at its own address** (`http://127.0.0.1:8183`, as openccu-lite documents it
  for addons) instead of through the web server; `-system` still takes another.
- **Which programs use a device**: `#/programs?device=<interface>/<address>` narrows the program list to the programs
  that name the device or one of its channels (with `:<channel>` to one channel), with the device's name on top and
  **✕** for all programs again. Other software asks the interface: `listProgramsUsing(address)` answers the programs
  with what each names of the device.
- **The navigation is a panel on the left** instead of a bar of eight tabs on top: eight places in three groups -
  *Programs* and *System variables*; *Devices* (with the tab *Firmware*), *Rooms and functions*, *Groups* and *Direct
  links*; *Activity* (with the tabs *History*, *Schedule* and *Triggers*) and *Settings* (with the tabs *General* and
  *Import*) - each with an icon. Every place has the same head - its name, its "?" and its tabs -, so what a place
  shows begins on the same line everywhere and nothing jumps between places. It folds to a rail of icons, and the browser keeps the choice; in a narrow window
  the rail is all it takes and the panel opens over the page. Its foot holds the guide, the version, the assistant
  and the theme; the number of alarms is a red count on *System variables*. Every address stays as it was
  (`#/history`, `#/import`, …).
- **One help icon, larger targets:** every "?" is the same 20 px icon right after the heading it explains, with a
  larger area to press; the ones after buttons are gone (their buttons say it in a tooltip). On a touch screen
  buttons, fields, list rows and the editor's buttons are large enough for a finger.
- **A Direct links tab** (de: *Verknüpfungen*): the devices' direct links, each as a sentence with its profile and
  times, grouped by sender, receiver or room, with a search and marks for links with errors, pending configuration,
  expert profiles and the virtual channel they act on. A link opens with all its values; `#/links?device=…` opens
  the tab filtered to one device.
- **Making, changing, testing and deleting direct links**: one sender to one or several receivers of the same type,
  with the profiles of the CCU's interface and a proposed name; every value is checked against the device's
  description before it is written, and when a step fails everything done so far is undone - no half set-up link
  stays behind. A battery device that is asleep gets the rest when it wakes up. *Test: short / long* makes the
  receiver act as on a key press; a deleted link can be made again with *Undo*. Changing links needs the level
  *configure* or above.
- **Users at *configure* and *operate* open Logic's page** with the Direct links tab alone: *configure* makes and
  changes links, *operate* sees them. Programs, variables, settings, the assistant and the import stay with
  *administer*.
- **The new link's sender and receivers are chosen from a table** - name, address, device type and channel type, each
  column sorted and filtered on its own, a ticked row marked; on a phone a list under the search.
- **The direct links as a table** with column headings - sender, receiver, what happens, channel, notes, output -
  sorted by a click on a heading and filtered per column; grouping by sender, receiver or room is an option, with
  folding groups. The notes are badges with their meaning as a tooltip and in a legend under the table ("also: 1
  program" leads to it); on a phone each link is a card. A link's page shows sender and receiver side by side and,
  on a wide window, what else acts on the receiver's output beside the form.
- **Several senders with several receivers in one go**: senders of one kind ticked together, every sender linked with
  every receiver, each link checked, set up and - when it fails - undone on its own; the whole set can be removed
  again and that undone.
- **Bridges between interfaces** (*Direct links → Bridges*): a key on one interface controls a dimmer or blind actuator
  on another - an HmIP button a BidCos-Wired dimmer, say. Logic links two virtual keys of the actuator's interface to
  it and presses them while the key is pressed: short switches, held dims or moves; two keys (up and down) or one key
  that turns. Each bridge shows its state, has test presses and is removed with its links. Bridges of
  ccu-addon-longpressdim are taken over when the page is opened and stay inactive until longpressdim is removed.
- **Configuration data waiting for a device** is shown wherever Logic writes - on a link's page, in the output view,
  under a new link's result and as the list's mark - with each device named and what to do about it by its kind
  (wait, press a key, trigger the sensor, press the system or teach-in button). The notice follows the device live
  and says *transmitted* once it has taken the data.
- **A journal of link changes** (*Changes*): who changed which link through Logic, when, and what it was before and
  after; a link's page shows its own entries.
- **An expert view**, switched by the *Expert view* button on every page it changes (the links, a link, an output,
  the devices) and kept with the user account: a device's internal links, the central unit's virtual keys as senders,
  addresses, channel numbers and every value of a link. It replaces the *internal links* checkbox. On a link's page
  the profile's fields and the expert view's values are one state: a change in either shows in the other at once,
  marked until it is applied; values that fit no profile are named an own setting and never put back. The profile's
  block keeps the height of the tallest profile, so nothing below it moves when another profile is chosen.
- **A program's page uses a wide window:** what the program looks at and its history stand beside its rules, and
  *More* stays in the row with the other actions.
- The addon now asks for the API scope `rpc:configure` (was `rpc:operate`) to write links.
- **An output view** for channels with virtual channels: the three virtual channels with their combination rule,
  every link, program and week program that feeds them, the formula and the value it gives.
- **The output view changes the virtual channels**: a channel's rule is chosen from the rules the device offers, with
  a table of what the output does before and after and a warning where A could never switch it on; it takes effect
  at the next level change of A, B or C, and *Undo* puts it back. A channel's level is set directly
  (also at *operate*); in the expert view the device's own keys move from A to C. A new link to B or C asks whether
  that channel's rule fits, and a program that reads A, B or C is told that the output's own channel reports what
  the device does.
- A program's page names the direct links that control the same channels.
- **The AI assistant prefers a direct link** where two devices can do a task by themselves, and proposes a program
  where a link cannot. It reads the links, the profiles a pair of channels offers and what an output's virtual
  channels combine, and proposes new links, changes, deletions, the device's keys moved to another virtual channel,
  a channel's rule and week-program entries as one card: each change in words, what may surprise, warnings, and a
  table of what the output does afterwards. Applied with the link editor's own steps, in the journal as the
  assistant's, undone with *Undo*; a link and a program for the same task come as one card. Links are never applied
  without asking.
- **A program's page has three buttons instead of eight**: *Edit*, *Run ▾* (evaluate now, run the first "Then", dry
  run) and *More ▾* (source, copy, versions, delete). The row fits narrow windows and phones.
- **The import report sorts its programs by what they ask of you**: not imported (red), to check (amber: a script kept
  as text, a missing device, a command) and as on the CCU (quiet notes, no bar); a line above the table counts them,
  each count a filter. The result pill says why it is what it is.
- **Calmer program views**: the on/off switch stands at the start of a program's row and beside its name, and a pill
  says only what needs attention (inactive, faulty, paused); *Properties* lists only what differs from a new program,
  and *evaluate at system start* is set in the editor. The condition lines read as a sentence in a block of readable
  width. Datapoints and values are named in the devices' words where the device data has them (*Setpoint
  temperature*, *Switching status … On*; the name itself in the tooltip), also in the editor's lists and the device
  picker's channel types, and several values read in the history as they do in the editor.

### Fixed

- A CCU program or system variable named "Null" made the record of that CCU's import unreadable: the next import of
  the same CCU was refused, and the imported objects lost their origin on the interface. The name is now written so
  that it reads back, and a record written before reads as well.
- Heating groups of BidCos thermostats could not be made while Logic was installed: the system asks every interface
  for its direct links, and Logic's interface did not know the question. It now answers that it has none.
- The notes the assistant's proposals leave in a program's or variable's history and in the list of link changes were
  English on the German page. They are now shown in the page's language, older entries included; so are the history's
  entries of imports, device helpers and changes made outside the page.
- The German guide addressed the reader as "du" in two places; it says "Sie" throughout now.
- The assistant's line for a proposal, a link question or a note showed the tool's raw name ("propose_program: …");
  every step is now said in words, as the reading steps were.
- On a phone the assistant's input cut its placeholder off; there it now leaves out the key hint.
- The remove buttons of a list variable's entries and of a command's arguments fell under their fields; they stand
  beside them now, on a phone too. *Save the report* was blue and underlined like a browser link, and the file
  field had the browser's own button; both look like the page's buttons now. On the Schedule tab *That is* stood a
  little higher than the rest of its row.
- In the dark theme the red buttons (delete, remove) had white text on light red, hard to read; they are the kit's
  danger buttons now, with dark text there.

## [1.0.0-beta.10] - 2026-12-11

The eleventh pre-release, for openccu-lite 2.0.0-rc.1 and later. **An AI assistant that explains programs, finds out
why one did not run and proposes new ones - off until you set it up, and only with an account of your own at a
provider** (an API key from Anthropic or OpenRouter, or a server of your own such as Ollama). Also new: a source
editor for programs.

- **An AI assistant, off until you set it up:** under *Settings → AI assistant* a provider is entered - Anthropic,
  OpenRouter, or a server of your own with an OpenAI-compatible interface (Ollama, LM Studio, vLLM) - and from then on
  the bar has an *Assistant* button that opens a panel beside the page.
  - It explains programs, finds out why one did not run and helps to build a new one; it reads programs, variables,
    runs, devices, the schedule and the guide for that, and it changes nothing by itself.
  - The key is stored on the system and never shown again; *Test the connection* says whether the address, the key
    and the model work. The model, how much it thinks, a daily limit of tokens and instructions of your own are set
    there too.
  - The answer is shown as it is written, each thing the assistant reads as a line of its own; *Stop* ends it. The
    line under the input shows the conversation's tokens, their cost (reported by the provider or estimated from a
    price list) and today's tokens.
  - A conversation runs in the addon and goes on when the page is closed; the browser keeps a copy of the last ten.
    Nothing is stored on the memory card.
  - Nothing goes out while you do not use it. *Runtime values* (on by default) decides whether it may read current
    values, recent runs and recorded history; secrets are never sent. Only a person's session can use it, never an
    API token.
  - What it would change or create it proposes as a card in the conversation: the change line by line, a dry run,
    and a mark on what needs a second look (a new webhook or command address, wake-on-LAN, a secret). A proposal is
    checked like a save before it is shown, and more strictly (it must be able to run, and every device value must fit
    its channel); *Apply* saves it with the assistant named in the history, *Undo* puts it
    back, *Open in the editor* takes a program proposal into the editor, *Discard* drops it.
  - *Apply without asking* applies proposals as they come, for one conversation only and never a marked one.
  - Buttons on the page ask it directly: *Explain* on a program and beside a problem, *Why?* under a run in the
    history, *Ask the assistant* in both program editors (the message carries the unsaved draft), and *Describe what
    you want* while there are no programs.
  - It recommends a direct link between devices over a program wherever a link can do the job.
  - It may keep short notes about this installation for later conversations - each one a line with *Undo* in the
    conversation, all of them listed, editable and deletable under *Settings → AI assistant*; at most 40, never an
    address, a secret or an instruction, written to the memory card at most 30 times a day.
  - The guide's chapter *The AI assistant* describes setup, proposals, the buttons, the notes, what leaves the system
    and the cost.

- **The remote's form stays put:** when its address changes between https:// and ssh, the buttons under it no
  longer move - by two pixels on a desktop, by a whole line on a phone.

- **A source editor for programs:** *Source* on a program's view, beside *Edit*, opens the program as the text of its
  file (YAML) - for everyone who would rather type than click. Both editors work on the same program.
  - What is wrong is said while you type, at its line: what is no YAML at all at once, everything else (a key the
    format does not know, a missing `trigger:`, a variable that is gone) a moment later, checked exactly as a save
    checks it.
  - *Save* (or Ctrl+S) is a save like any other: checked, also against the devices, written in the addon's own form
    and kept as a new version. Comments of your own in the text are not kept; `note:` is the place for remarks.
  - *Versions and differences* shows the program's versions beside the text, each compared line by line with the
    text in the editor - with the newest version chosen that is what you changed and did not save yet. A version is
    taken into the editor with one click; nothing is saved by that.
  - A program that was saved somewhere else while you were editing it is never written over without a word: the save
    is held, the editor compares your text with what is saved now, and a second save writes it.
  - The dry run is one click away, search and replace, undo and folding are the editor's own, and it works on a phone,
    light and dark. The editor ([CodeMirror](https://codemirror.net)) is loaded only when a source is opened.
  - The guide's section *The source editor* describes it.

## [1.0.0-beta.9] - 2026-12-10

The tenth pre-release, for openccu-lite 2.0.0-rc.1 and later. **About a twentieth of the writes to the memory card
under load.**

- **Far fewer writes to the memory card under load:** with 300 programs, 800 variables and about a hundred writes a
  minute the addon wrote about 0.35 MB a minute; now it writes about 0.015 MB a minute (measured on a Raspberry Pi 3).
  - The History lives in memory and goes to storage every 15 minutes and at every stop - only its new entries,
    compressed, each written once. Before, every entry was appended at each turn of the state and the whole file
    was written anew whenever it had doubled.
  - A change of the delays goes to storage within 15 seconds (was 5), and only what came and went, not the whole
    list. A delay shorter than a minute is not written while the addon runs: after a power cut it would be past due
    anyway, as a start of the system takes about a minute. A stop writes it too.
  - The changes of the state are compressed.
  - A power cut now costs at most the last 15 minutes of the History and a delay set in the last 15 seconds; what
    you enter and alarms are on storage within seconds, as before. The guide's section *Writing to storage* says
    what goes where.
- **Once after the update** the History is taken over from its old file (`state/trace.jsonl`) into the new ones and
  the old file is removed.

## [1.0.0-beta.8] - 2026-12-08

The ninth pre-release, for openccu-lite 2.0.0-rc.1 and later. **Software can tell an unknown system value from 0 and
sees what a run of a program did.** Thanks to @SukramJ for both reports.

- **Software can tell a system value that is not known from a real 0:** the number of service messages and the duty
  cycle before the system has said them, and the sun's azimuth and elevation without a location, were served as 0
  on the interface "Logic". The system values now have a datapoint `VALUE_KNOWN` beside `VALUE` (read, and an event
  with every event of `VALUE`): `false` while the value is not known, `VALUE` then stays 0 as before. A variable
  always has a value and has no `VALUE_KNOWN`. (#1, @SukramJ)
- **Software sees what a run of a program did:** a program has a datapoint `RUN_RESULT`, an event at every run of
  the program - the number of the block that ran, 0 for *Else*, and -1 when no block ran (a condition that does not
  hold and no *Else*), which so far sent nothing at all. After `RUN` a client thus learns whether the program ran
  anything. `LAST_RUN` stays the block that ran last. (#2, @SukramJ)
- **Once after the update** the system values and every program are reported as deleted and new to software that
  follows the interface: their description has a new datapoint, and its fingerprint (`FIRMWARE`) changes with it.
  Variables are not affected.
- The guide's chapter *For other software* names both datapoints and the two sun values among the system values.

## [1.0.0-beta.7] - 2026-12-05

The eighth pre-release, for openccu-lite 2.0.0-rc.1 and later. **Imported system variables and programs say where
they came from, so other software finds them again.**

- **Other software finds imported variables and programs again:** a system variable or a program that was imported
  from a CCU now says in its device description on the interface "Logic" where it came from - `LOGIC_REGA_ID` (its id
  in the CCU's ReGa database), `LOGIC_REGA_SERIAL` (the serial number the CCU went by) and `LOGIC_DESCRIPTION` (its
  description). An integration that knew the object on the CCU, Home Assistant's for one, can give it the same
  entity again instead of a new one. Objects made on the addon's page have none of the three. The import reads the
  serial number from a system backup, and takes the system's own for the database kept on the system; a CCU imported
  with an earlier version gets it with one more import of its backup, which updates the same files. The guide's
  chapter *For other software* describes the fields.

## [1.0.0-beta.6] - 2026-12-02

The seventh pre-release, for openccu-lite 2.0.0-rc.1 and later. **No more stack traces in the system's journal
every minute; HmIP keys used in programs report their presses; more displays.**

- **No more stack traces in the system's journal every minute:** reading the number of service messages and the duty
  cycle, the addon also asked the virtual heating groups (VirtualDevices), which know neither question - and the HmIP
  server wrote each of those two calls a minute into the journal with a full stack trace, most of the journal on a
  system that runs for a while. The heating groups are no longer asked, and a process that does not know one of the
  two questions is asked it once and then left alone until it restarts.
- **HmIP keys used in programs report their presses:** an HmIP remote control or wall button reports a key press
  only while the system has been told that the key is used - on a CCU its logic does that. The addon now tells the
  system for every HmIP key its programs' conditions name, at its start and whenever programs are created, changed,
  deleted or imported (and that a key is no longer used once its last program is gone). BidCos keys report anyway. A
  system that does not yet let addons make that call gets one line in the log, and the addon asks again every 10
  minutes.
- **More displays for the activity *Display*:** besides the HmIP-WRCD it now composes the HM-Dis-WM55 (six lines with
  a colour each), the HM-Dis-EP-WM55 (three lines, a signal tone and a flash) and the homebrew e-paper display
  HB-DIS-EP-42BW (ten lines) - each line its own text or one the device keeps, with an icon - and takes the
  HB-DIS-EP-75BW's command as the CCU writes it. The command goes out as the bytes the CCU's own dialogs write
  (`SUBMIT`), with the CCU's character table; a CCU program's string for such a display can be converted into the
  composer's lines. Built from the CCU's dialogs and the devices' descriptions, not yet seen on the devices themselves.
- **The device picker lists only what fits:** opened for a condition, it lists the channels with a datapoint to look
  at; for an activity those with one to write; for *Several values* those that take several values; for a display
  only displays; for a computed value's input the channels with a number - and says how many others it leaves out.

## [1.0.0-beta.5] - 2026-11-29

The sixth pre-release, for openccu-lite 2.0.0-rc.1 and later. **Far fewer writes to the memory card, lists that sort
and filter, the location from a map.**

- **The addon writes far less to the memory card:** it wrote its whole state within half a minute of every change -
  on a system with device helpers that was every report of a meter, about 2 MB an hour. Now it writes only what
  changed, and each kind of change when it has to be safe: a delay, an alarm and what you enter within seconds; a
  value a program changed and a program's run within 20 seconds, or every 15 minutes when such changes keep coming
  (a setting too: *Changed values at the latest after*, 1 minute to 1 hour);
  what comes back by itself after a power cut - the counting of device helpers, computed values - every 6 hours and
  when the addon stops. The interval is a setting (*Settings → Writing to storage*, *Write everything else every*,
  1 minute to 1 day). A stop, a
  restart or an update loses nothing, as before; after a power cut a device helper counts on from the stored reading
  of its device, so its amounts are whole again with the device's next report. The guide's section *Writing to
  storage* says what is written when; the Settings tab shows how often the addon has written since its start.

- **The lists of programs and system variables look like Homematic Manager's tables and can be sorted and
  filtered:** a click on a column label sorts by it (again: the other way round, a third time: as the list comes),
  text the German way, times and numbers by their value. The search finds the rows with every word of it; a line of
  filters narrows the list by column, the programs' state and the variables' type from a list of choices. The labels
  and filters stay while the rows scroll, the columns keep their places, and in a narrow window the list scrolls
  sideways inside itself. Sorting, search and filters are in the page's address, so a reload, a link and the browser's
  back show the same list. The page takes its tables and its bar from the shared UI kit (occulite-ui 0.2.0).

- **The location can be taken from the browser and set on a map:** on the Settings tab, *Use the browser's location*
  asks the browser (over HTTPS; the page says why when it cannot be asked), and *Set on a map* unfolds a map to click
  or drag the point on. Without a location the map shows Germany, Austria and Switzerland. The map's tiles come from
  OpenStreetMap's tile server (`tile.openstreetmap.org`), fetched by the browser only once the map is unfolded; the
  fields work without it.

- **The page's address names where the page is:** the tab, and the program that is open on the Programs tab or chosen
  on the History tab. A reload stays there, a bookmark or link opens it, and the browser's back and forward walk
  through what was shown. An address the page does not know opens the programs.

- **The system values "Servicemeldungen" and "DutyCycle" have their values:** they stood at 0. The number of service
  messages and the duty cycle now come from the system's interface processes, once a minute.
- **A system value that is not known is a dash, not a 0:** the sun's azimuth and elevation without a location (the
  list says so and leads to the settings), the service messages and the duty cycle until the system has answered. The
  tooltip says why.

- **The bar on top of the page looks like Homematic Manager's:** the same height, the tabs as tall as the bar and
  lying on its line, the alarm count, the version, the ?-link and the theme switch in one line at the right. In a
  narrow window the bar is two lines of that height, and the tabs scroll in theirs instead of shrinking.

- **A duration too long for the clock is refused:** a file that named millions of hours (`after: 7000000h`) was read
  as some other duration. A duration is at most a hundred years now, and anything longer is an error of the file.

- **A device's name and its datapoint are two words again:** a program's view read "Steckdose FlurSTATE", the
  Triggers tab "Thermostat BadACTUAL_TEMPERATURE" and a run's value ran into its hint - also for a screen reader and
  when the text is copied.

## [1.0.0-beta.4] - 2026-11-26

The fifth pre-release, for openccu-lite 2.0.0-rc.1 and later. **openccu-lite's "Import" link opens the import.**

- **The import opens from openccu-lite's link on its own tab:** the welcome page's and the backup page's "Import"
  link (`/addons/logic/#/import`) opened the page on the programs, one click short. The address now names the tab
  the page opens on, and follows it while it carries one, so a reload stays on the same tab.
- **The catalogue describes Logic for users:** a description and a note in plain words; the technical account (the
  rights it uses, the interface on the system alone, what it contacts) is under *Details* and in the install question
  on openccu-lite 2.0.0-rc.5 and later.

## [1.0.0-beta.3] - 2026-11-25

The fourth pre-release, for openccu-lite 2.0.0-rc.1 and later. **HmIPServer now stays subscribed to the interface
"Logic"** - before, it was dropped ten events after each of its starts.

- **HmIPServer stays subscribed to the interface "Logic":** it could not read the events Logic sent it (every event's
  method name was written as a typed string), answered each with nothing, and after ten events Logic dropped it until
  HmIPServer's next start - ten error messages in HmIPServer's log after every start. Events now name their method in
  the form HmIPServer reads; other software reads both forms. Logic's log line for a dropped subscriber now says why
  the last call failed.
- **The import report names a CCU's built-in rooms as the CCU shows them:** "Wohnzimmer" (or "Living room"), not
  `roomLivingRoom`, the name the CCU keeps them by.
- **The import's summaries count in the singular where a number is one:** "Übernommen: 3 Programme (davon 1 inaktiv)
  und 6 Systemvariablen" instead of "1 der Programme sind inaktiv"; the dry run and the report file say it the same
  way.
- **German texts write "Script"**, not "Skript" - on the page, in the guide, the import report and the catalogue
  description.

## [1.0.0-beta.2] - 2026-11-25

The third pre-release, for openccu-lite 2.0.0-rc.1 and later. **The interface "Logic" listens on port 31310 now**
(see below). An update straight from 1.0.0-beta.0 also brings 1.0.0-beta.1's changed descriptions: its first start
then reports every variable and program once as deleted and new to software that follows the interface - no fault,
names, rooms and values stay. An update from 1.0.0-beta.1 leaves the descriptions as they are.

- **The interface "Logic" moves to port 31310** (it was 39310): that port lies in the range the system takes
  ports for outgoing connections from, and while another program's connection held it, Logic did not start - after a
  fresh install it failed for minutes. Software that reaches Logic through the system's programming interface
  (lite-rpc) by its name notices nothing: the system lists the interface at its new port after the update. Only a
  script that called 127.0.0.1:39310 directly needs the new port.
- **A push of the history no longer fails now and then while a change is saved:** with a remote set, a push that
  ran while the next change was written could end with "the remote did not answer as expected: ref file is empty"
  or "… object not found" until the next push. The history's references are now written whole, and the temporary
  files of new entries no longer lie where a push looks for the history's stored entries.

## [1.0.0-beta.1] - 2026-11-24

The second pre-release, for openccu-lite 2.0.0-rc.1 and later; the system's tiles for programs and system variables
under Control come with openccu-lite 2.0.0-rc.4. **The first start after this update reports every variable and
program once as deleted and new** to software that follows the interface "Logic" (their description changed, see
below) - in its logs that is no fault, and names, rooms and values stay.

- **No reboot asked for after the first install:** installing the package no longer ends with "an addon asked for a
  reboot to finish its installation" - the system starts Logic right away, and a reboot was never needed.
- **Fewer writes to storage with logged variables:** the kept changes of logged variables are no longer part of the
  state file, which was written whole twice a minute and grew with them (megabytes with many logged variables). They
  have a file of their own (`state/log.jsonl`) that only gets the new changes; the changes kept so far are moved over
  at the first start.
- **Less memory with many programs:** every program kept its last 200 entries of the run history in memory beside
  the 5000 of all programs together - with 300 programs the daemon grew by tens of megabytes within hours. A program
  now keeps its own last 20 beside the common 5000; what the History tab and a program's view show of the last hours
  is the same. The daemon also collects unused memory earlier.
- **The interface says more about variables and programs:** a boolean's own texts for false and true
  (`VALUE_LIST`), *visible* and *internal* (the value channel's `FLAGS`), and a program that is not operable is
  described without a writable `RUN`. The system's Control page uses it for its tiles of programs and system
  variables. After the update every variable and program is reported once as deleted and new to software that follows
  the interface.
- **A client that registers again after an update learns of changed objects:** the interface told a client that
  knew its devices nothing when their description had changed while it was away; it now reports such a device as
  deleted and new, as it does while it runs.

## [1.0.0-beta.0] - 2026-11-22

The first pre-release, for openccu-lite 2.0.0-rc.1 and later. Much of it has been tested only on test systems and
against a simulated system; some of the device forms and the HmIP-WRCD's display have not yet run on a real device, and the device helpers have not yet counted on a real
metering device (their arithmetic follows the CCU's counter scripts line by line).
Please report what behaves differently from the guide.

- **Programs as known from the CCU:** *If … Else if … Else*, AND/OR, every condition with its trigger kind (*when
  changed*, *when updated*, *check only*), negated lines, activities immediately or delayed, *stop running delays for
  these targets first*; time modules with patterns, validity, the clock change and astro (sunrise and sunset, the
  twilights).
- **System variables:** boolean, value list, number, string and alarm, with labels, unit, limits and channel; a value
  at system start; the system values `alarm-messages`, `sun-azimuth` and `sun-elevation`.
- **The import** from a system backup (`.sbk`), the file `homematic.regadom` or the ReGa database the system kept after
  the switch: a dry run with a report first, devices matched by address, every inactive program with its reason, a
  second import updates the same files.
- **Beyond the CCU, without a script:** *holds for* on a condition line, a random delay, *on for* (`ON_TIME` in the
  same command), astro points, several values of a channel in one command, forms for signal lights, sounds, sirens,
  coloured lights and blinds with slats, the HmIP-WRCD's display, webhooks, Wake-on-LAN, computed values (dew point,
  absolute humidity, difference, sum, average, minimum, maximum).
- **Commands** in place of `system.Exec`: a program of the system with a time limit, in the background or waited for,
  its output and exit code into variables, with the addon's rights only - never as root, and never holding up another
  program. A script that is a single `system.Exec` is imported as a webhook, Wake-on-LAN or a command, inactive.
- **Device helpers** count on what the CCU's hidden counter programs counted - energy, feed-in, gas, water, rain and
  sunshine, the total, today and yesterday - and take over the CCU's readings on import.
- **Traceable:** every program and variable is a readable YAML file with a history (versions to compare and bring
  back, optionally pushed to a git remote); for every run the History tab shows what the program saw and did, and why
  it did not run; a dry run per program; the Triggers tab and the Schedule show what triggers what and what is due.
- **For other software:** programs and variables are devices of the interface `Logic`, which listens on the system
  itself only.
- The page in German and English, with a guide in both languages and a chapter for everyone who comes from a CCU.
