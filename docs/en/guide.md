# Logic: guide

This guide describes the addon **Logic** for openccu-lite: programs, system variables and devices. It grows with the addon: every
feature is described here as soon as it exists. The addon's page links to the matching section with its **?** icons.

## <a id="overview"></a>Overview
The addon runs programs as known from the CCU (*If … Then … Else*) and holds system variables. It imports both from
a CCU backup or from the ReGa database kept on the system after the switch. A program without a script then behaves
as it did on the CCU.

There are no scripts, on purpose. For everything beyond simple automations, Node-RED (RedMatic), Home Assistant or
ioBroker are the better tools.

Whoever comes from a CCU starts with [Coming from a CCU](#from-ccu).

The navigation on the left has eight places: **Programs** and **System variables**; **[Devices](#devices)** - with the
tab **[Firmware](#device-firmware)** -, **[Rooms and functions](#device-rooms)**, **[Groups](#device-groups)** and
**[Direct links](#links)**; **Activity** - with the tabs **History**, **Schedule** and **Triggers** - and **Settings**,
with the tabs **General** and **Import**. Every place has the same head: its name, the "?" that opens this guide at
the place, and its tabs; what a place shows begins on the same line everywhere. Its
foot holds the guide, the version, the assistant once it is set up, and the theme. A click on the button at its top
folds it to a rail of icons (the browser keeps the choice); in a narrow window the rail is all it takes, and the button
opens it over the page. The page's address names the tab that is open, and the program that is open on the Programs tab or
chosen on the History tab (`…/addons/logic/#/programs/<program>`): a reload stays where it was, a bookmark or a link
opens that place again, and the browser's back and forward walk through what was shown.

## <a id="from-ccu"></a>Coming from a CCU
This chapter is for everyone who had programs and system variables on a CCU3 or on OpenCCU (RaspberryMatic) and now
runs openccu-lite. In short: you import them, the programs without a script go on doing what they did, and the page
tells you about every program that needs a look. [The CCU's quirks in plain words](#quirks) lists what such programs
have always done that surprises people - and says for each whether it is the same here.

### <a id="from-ccu-steps"></a>The switch, step by step
1. **Open Settings › Import and choose the source.** After a switch from (Open)CCU the system has kept the CCU's
   database as it was on that day: *Read the kept database*. Otherwise take a system backup (`.sbk`) or the file
   `homematic.regadom` ([Sources](#import-sources)).
2. **Read the report.** The import first is a [dry run](#import-dry-run): nothing is written. The report names every
   program with its result - imported, imported but inactive with the reason, not imported with the reason - and
   notes where a program may surprise you ([The report](#import-report)). You can save it as a file.
3. **Import.** A program is active afterwards when it was active on the CCU, every device it uses exists on this
   system and nothing else stands against it. Every other program comes in inactive. With *import every program
   inactive* nothing starts switching at all - the choice for a first look, and for somebody else's backup.
4. **Go through the inactive programs.** The reason is in the report:

   | Reason | What to do |
   | --- | --- |
   | devices are missing on this system | Teach the device in on this system - it keeps its address, so the program is complete then. If another device of the same type takes its place, [replace the device](#replace-device) in all programs at once; or edit the program and choose another device. Then switch the program on |
   | it holds a script | Scripts never run here. If the script did something simple, build it from condition lines and activities ([Beyond the CCU](#additions) has what often needed a script on the CCU); otherwise do the task in Node-RED (RedMatic), Home Assistant or ioBroker. Remove the script from the program before you switch it on |
   | a `system.Exec` became a command | The script was one `system.Exec`, and is now the activity [Command](#command) with the same line. It runs with the addon's rights here, not as root, and only with programs this system has: look at the command, try the program with *Run the first "Then"* and read the [history](#trace), then switch it on |
   | it uses CUxD | CUxD does not exist here. Remove or replace those lines |
   | it holds a special value ("last value" or similar) | The activity is skipped until you give it a value in the editor |
   | a time module contradicts itself, or the database holds a field this version does not know | Open the program, look at the place the report names, and save it |
   | it was inactive on the CCU | Nothing: it is as it was |

5. **Set the location** on the Settings tab if the report says the source had none: without it no astro time module
   triggers ([The location](#time-location)).
6. **Try a program before you trust it.** *Dry run…* on a program's view shows what the program would do now, or if
   one of its lines reported a value, without doing it ([Dry run](#dry-run)). The **Triggers** tab shows what triggers
   what, the **Schedule** tab every time module with its next time.
7. **Decide what happens after a power cut.** As on the CCU, every imported program is checked once after a start of
   the system; the report names them, and each has its own switch for it ([After a system start](#start)).
8. **Watch the History tab for the first days.** It shows every run with what the program saw and did, and - once
   you pick a program - why it did *not* run ([History](#trace)). That is the place to look when a program does
   something else than it did on the CCU.
9. **Point other software at the interface `Logic`.** What read or set the CCU's system variables or started its
   programs finds them there, as devices of an interface the system offers like the radio interfaces
   ([The interface "Logic"](#interface)).

Importing again later is safe: another import of the same CCU updates the same files instead of making everything a
second time ([Importing again](#import-again)).

### <a id="from-ccu-where"></a>Where you find what
| On the CCU | Here |
| --- | --- |
| The program list and the program editor | the **Programs** tab: the list, a program's view, *Edit* ([Editing a program](#editor)) |
| *Start* beside a program | *Run the first "Then"* on the program's view; *Evaluate now* checks the conditions first ([Starting a program by hand](#program-run)) |
| The system variables - their values in one place, their definitions in another | the **System variables** tab: both in one list ([Variables on the page](#variable-page)) |
| The time control dialog | the time control form in the editor ([Time control in the editor](#editor-time)); every time module of every program is on the **Schedule** tab |
| The column "last execution" | the **History** tab, with the reason for every run and for every run that did not happen |
| The alarm messages | on top of the **System variables** tab while an alarm is triggered; their number is on **System variables** in the navigation, in red ([Alarms](#alarms)) |
| The service messages | not in this addon: the system shows them itself |
| A device's energy counter, rainfall and sunshine duration (the CCU creates them when a device is paired) | [device helpers](#helpers) on the **System variables** tab; the CCU's counters come with the import and count on |
| The location for sunrise and sunset | the **Settings** tab ([The location](#time-location)) |
| The script editor and "test script" | do not exist |
| *active*, *visible*, *operable*, *internal* of a program | the same four properties, plus *evaluate at system start* |
| The checkbox "before executing, stop all running delays for these activities" | *End running delays for these targets first* in the editor ([Activities and delays](#delays)) |
| Getting an earlier state of a program back (on the CCU: restoring a backup) | programs and variables are readable files with a history; every earlier version can be brought back ([Versions](#versions)) |

### <a id="from-ccu-not"></a>What does not come along
- **Scripts.** A program with a script comes in inactive, with the script kept as text. Two one-line scripts are
  recognised and become activities: running a program and switching one on or off ([What is imported](#import-what)).
- **CUxD devices.**
- **What a script did with `system.Exec`** comes along only when the script is nothing but that one call: it becomes
  a webhook, a Wake-on-LAN or a [command](#command) ([What is imported](#import-what)). A command runs with the
  addon's rights, not as root: what needed root on the CCU does not work.
- **Rooms, functions and device names:** the system took them over itself at the switch. **Users and favourites** are not
  this addon's business. **Direct links** are kept in the devices and come along with them; the
  [Direct links](#links) tab shows them.
- **The CCU's hidden counter programs** for energy, gas, water, rain and sunshine: they are scripts. Their variables
  come in with their readings, and a built-in [device helper](#helpers) counts them on - without a jump at the
  device's first report.
- **A triggered alarm:** the CCU's database stores no alarm state, so every alarm variable starts as "never
  triggered".
- **The numbers of service messages and the duty cycle** exist as [system values](#system-values), fed from the
  system once a minute: imported programs that check them go on working.
- **Whatever a program did only because it was damaged.** On the CCU a program could behave oddly after it had been
  edited in two browser tabs or copied, and people learned to "create the program anew". The import reads the program
  as it is written; if it relied on such damage, it behaves correctly here - which is differently.

## <a id="quirks"></a>The CCU's quirks in plain words
Programs of a CCU do a number of things that are not what their words suggest. Whoever has programs that work has -
knowingly or not - built them around these things. So the addon keeps them, for imported programs and for new ones
alike; it corrects only what was plainly a fault of the CCU, and for all programs. Nothing here is taken from a manual:
each point was measured on a real CCU and is tested with every change to the addon
([How "as on the CCU" is checked](#compared)).

When in doubt about one program, do not guess: the [History](#trace) tab says for every run which line triggered,
what every line saw and which block ran, and the [dry run](#dry-run) says it beforehand.

### <a id="quirks-kept"></a>Kept: the same as on the CCU
**When a program runs**

1. **A trigger says when the program looks, not what must be true.** Whatever triggers, the program goes through all
   its blocks from the top with the values of that moment and runs the first one that is true. That need not be the
   block the triggering line is in. ([When a program runs](#triggers))
2. **"Trigger when changed" means: the line's answer changed - not its value.** With *temperature greater than 10*,
   a step from 6 to 12 triggers, from 12 to 15 does not, from 15 to 8 does again - and then the condition is false, so
   it is the *Else* that runs. For a program that should run at every new value, the trigger *at every change of the
   value* exists here.
3. **"Trigger when updated" fires at every report, also with the same value.** A thermostat reports every few
   minutes, a sensor with every measurement. The comparison in the line does not matter for the triggering.
4. **"Check only" never starts anything.** A program with only such lines never runs by itself; the list marks it.
5. **The *Else* runs much more often than most expect:** at every check in which no block above it is true. With a
   "when changed" line that is the moment the line becomes false; with a "when updated" line it is every report while
   the condition is false. A program with an *Else* does something at every check. ([Else](#else))
6. **A "when changed" line in an *Else if* can trigger at every write.** While a block above it is true, the program
   stops there and never looks at that line. From then on every write of its variable - also the same value - runs the
   program again (the block above, once more), until the block above is false. The import report names the programs
   this concerns.
7. **Writing the same value again is an update, not a change.** Only "when updated" lines react to it.
8. **A text under "when changed" triggers only when it starts or stops being the text in the line** - never from one
   other text to another.
9. **A key press line triggers at every press,** a long press at every repetition. When something else triggers the
   program, a key line counts as true once the key has been pressed. Logic tells the system which HmIP keys its
   programs' conditions use (`reportValueUsage`, as the CCU's logic does): an HmIP remote or wall button reports its
   presses only then; BidCos keys report them anyway. A system that does not yet let addons make that call gets a line
   in the log once and is asked again every 10 minutes; until it is updated, a key that only Logic uses may not
   report its presses.
10. **A number range is "from … to less than …":** the first value belongs to it, the second does not. A range whose
    first value is above its second (*from 50 to less than 20*) is never true.

**Delays**

11. **A delay counts from the trigger,** not from the activity in the line above.
12. **A delayed activity is not checked again when it is due.** It is carried out even if the condition has become
    false in the meantime. *Window open for ten minutes* is therefore better built with *holds for*
    ([Beyond the CCU](#additions)) than with a delay.
13. **Two triggers, two executions.** If the program triggers again while a delay is pending, the first one stays and
    a second one is added - unless the block has the checkbox that ends running delays.
14. **That checkbox ends delays by target, not by program.** Before the block runs, the pending delays for the
    devices and variables *this block* writes are removed, **whichever program** scheduled them. That is why an
    immediate "off" in the *Else* ends the delayed "off" from the *Then*; a block that writes something else ends
    nothing. The import report names programs that end each other's delays. ([Activities and delays](#delays))
15. **With the checkbox and "trigger when updated" a delay may never run out:** every report starts it anew.
16. **Switching a program off does not end its pending delays.** The Schedule tab lists them and can end each.

**Starting**

17. **"Start" checks nothing.** *Run the first "Then"* runs that block without a look at the conditions, also of an
    inactive program - and so does a program started by another program's imported `ProgramExecute()`.
18. **After a start of the system every active program is checked once** - the first true block runs, otherwise the
    *Else*. A program without conditions runs its *Then* at every start; a program with nothing but points in time
    runs its *Else*. Imported programs have this switched on, new ones off. ([After a system start](#start))
19. **Presence is true after every start,** whatever it was before.

**Time**

20. **A time module triggers even when its line says "check only".** To use a time of day as a mere condition, set a
    variable from a small program of its own and check the variable. ([Time modules](#time))
21. **A time range triggers twice: at its begin (true, *Then*) and at its end (false, *Else*).** A program with
    several time modules gets the begin and the end of each.
22. **A point in time is true for its instant only.** When anything else triggers the program, the line is false.
23. **An interval counts from midnight - or from the begin of its range - and starts again every day,** so the last
    interval before midnight can be shorter. An interval with a point in time fires once a day, at that point.
24. **For a range over midnight the weekday is that of the day it begins on:** *at the weekend from 20:00 to 10:00*
    ends on Monday at 10:00.
25. **In the night of the clock change an interval keeps its spacing,** so its times are not the usual ones on the
    clock that day. ([The clock change](#time-dst))

**Values**

26. **A program may write a number beyond the variable's limits,** and other programs see that value. The limits hold
    for input by a person and by other software. ([The limits of a number](#variable-limits))
27. **An alarm variable is a logic value to programs.** Triggered again while it is not acknowledged, it only counts
    up and only "when updated" lines react; writing false is acknowledging. ([Alarms](#alarms))
28. **A delay of 24 hours or more that the CCU stored as zero** - it did that with every one - comes in as
    *immediately*, because that is how the program has been running. The report says so; set the delay you meant.

### <a id="quirks-fixed"></a>Corrected: where the CCU was at fault
These hold for every program, imported or new. The table [What differs from the CCU](#differences) has them side by
side.

1. **Saving and switching on never run a program.** The CCU ran a new program once at its first save and every
   program once when it was switched on. Here *Evaluate now* is a button.
2. **Activities run in the order they are listed,** one after the other. The CCU promised no order; people forced one
   with delays of a second, which keep working.
3. **One check per event.** Two lines that trigger at the same moment, or two identical time modules, ran a block
   twice on the CCU.
4. **Pending delays survive a restart.** The CCU lost them. One that came due while the addon was stopped is dropped,
   not caught up.
5. **A program that triggers itself is stopped:** after 20 runs in 10 seconds it pauses for a minute and is marked
   ([Loop guard](#loop-guard)). On the CCU it ran until somebody noticed.
6. **Commands to radio devices go out with a short pause between them** ([Write commands](#pacing)), also after a
   system start. The CCU sent them in a burst, and people spaced them by hand.
7. **The last run is the last time a block ran.** The CCU's "last execution" also moved when nothing was run.
8. **A delay may be as long as you like.** (See point 28 above for what the import does with the CCU's zero.)
9. **A value list entry is named by its text.** On the CCU a program remembered the entry's number, and changing the
   list silently changed what existing programs meant. Here renaming an entry renames it in the programs, an entry in
   use cannot be removed, and the type of a variable in use cannot be changed. ([Types](#variable-types))
10. **What is not known is not known.** A line on a device that has not reported since the start is false - the CCU
    worked with made-up start values (0 °C, "closed") and triggered programs on them. The first value a line sees
    after a start is not a change, and a restored value triggers nothing.
11. **A check never asks the device.** A line always uses the last value the device reported; no program sends a
    status request over the radio.
12. **"Every *n* months" is counted correctly,** and a day a month does not have (the 31st in April) simply does not
    happen. ([Patterns](#time-pattern))
13. **A time the night of the clock change does not have** (02:30 in spring) happens at the moment the clock jumps;
    an old CCU fired it an hour early. **A delay is a duration** in that night too.
14. **Time modules wait for the clock.** After a start without a set clock nothing fires on a wrong time.
    ([The clock of the system](#time-clock))
15. **Sunrise and sunset are the real ones.** The CCU's are off by up to about ten minutes, so an imported astro
    program runs some minutes earlier or later than it did. ([Astro](#time-astro))
16. **A triggered alarm survives a restart.** The CCU forgot it.

### <a id="quirks-gone"></a>Gone with the scripts
- A delayed script could not be ended, and a script that waited held up every other program: there are no scripts,
  and nothing a program does makes another one wait - a [command](#command) that takes its time holds up its own
  block at most, and only when it is told to.
- A script could change a variable silently, without triggering anything. Here every write is an update, and a
  different value a change.
- The limits on the number of programs and variables a CCU has do not exist.

## <a id="programs"></a>Programs
A program is a chain of rules: *If…*, any number of *Else if…* and at most one *Else…*. Every rule with a condition has
condition lines and activities. Programs imported from a CCU that hold no script behave here as they did there – with
the quirks existing programs have grown used to, and with a few corrections named below.

### <a id="program-list"></a>The program list and one program
The **Programs** tab lists every program: its state (*active*, *inactive*, *faulty*, *paused*), its name and
description, its [marks](#program-marks), what [triggers](#triggers) it, the last run with the block that ran (*Then*,
*Else if …*, *Else*) and the [next time](#time-next) a time module triggers it. The list can be
[sorted, searched and filtered](#lists). Internal programs are hidden and can be shown (*show the internal programs*,
beside *New program*).

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/01-programs-dark.png"><img alt="The program list" src="../screenshots/en/01-programs.png"></picture>

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/02-program-dark.png"><img alt="A program" src="../screenshots/en/02-program.png"></picture>

- The **switch** at the start of a row turns a program on or off; the same switch stands beside the name on the
  program's view. A program with a script or with a fault (a variable or a program it refers to is gone) cannot be
  switched on. The column **State** says only what needs attention - *inactive*, *faulty*, *paused* - and stays empty
  for an active program.
- A click on the row - anywhere but on its switch - opens the program the way the CCU shows it: *Condition: If…*, *Else if…*, *Else…*, each with
  its condition lines and their trigger mode, and *Activity: Then…* with the activities (*immediately* or *delayed
  by*). Lines that trigger the program are marked ⚡. A device this system does not have is shown by its address.
- Datapoints and their values are named in the devices' words where the device data has them (*Setpoint temperature*
  rather than `SET_POINT_TEMPERATURE`, *Switching status … On*); the datapoint's own name is in the tooltip.
  [Several values](#values) read as in the editor ("Sound file 1, Volume 60 %, 1 repetition"), on the program's view
  and in the [history](#trace) alike.
- **Properties** on the program's view lists only what differs from a new program: *not visible*, *not operable*,
  *internal*, *evaluated at system start*.
- A program's view has **Edit**, the menu **Run ▾** - **Evaluate now** and **Run the first "Then"** start the program
  by hand (see below), **Dry run…** tries it - and the menu **More ▾** with **Source**, **Copy**, **Versions…** and
  **Delete…**.
- The column **Next time** says when a time module next triggers the program.

**New program**, and **Edit**, **Copy** and **Delete…** on a program's view, are described under [Editing a program](#editor).

Every row of the list has the same height. A text that does not fit its column - name, description, triggers - is
cut with "…"; the whole text appears when the pointer rests on it. On a phone each program is a card of two lines: the
name with its switch (and its state when it is *inactive*, *faulty* or *paused*), then what triggers it, its next run
and its [marks](#program-marks).

### <a id="program-list-device"></a>The programs that use a device
The program list can be narrowed to the programs that use **one device**: every program that names the device or one
of its channels anywhere - a condition line, an activity, a computed value's input - and no other. The address of
the page says which device, with the interface in front and, for one channel only, the channel after a colon:

`/addons/logic/#/programs?device=HmIP-RF/0001D3C99C3C93` (the device) · `…?device=HmIP-RF/0001D3C99C3C93:1` (its channel 1)

The line on top of the list then shows **Device:** with the device's name (its address while the system does not
know it); **✕** shows all programs again. Search, filters and sorting work as ever, inside the device's programs.
A device's page in the [Devices](#devices) area opens the list this way (*Show in the programs*). Other software asks the same question
through the interface: [`listProgramsUsing`](#interface-using).

### <a id="lists"></a>Sorting, searching and filtering the lists
The lists of programs and of system variables are tables of the same kind as Homematic Manager's: the list's buttons,
its search and the number of its rows in the line on top, the column labels, then the rows. The labels stay while the
rows scroll. Every row has the same height; a text that does not fit its column
is cut and is whole in the text at the pointer.

- **Sorting:** a click on a column label sorts by that column (▲), the next click the other way round (▼), the third
  shows the list as it comes again. Text is sorted the German way - umlauts with their base letters, numbers in a name
  by their value (*Kanal 2* before *Kanal 10*) -, times by the time, values by the number where they are numbers, the
  state with what needs attention first (*faulty*, *paused*, *active*, *inactive*). Rows that are equal in the sorted
  column keep the order they had. A cell without a value (no description, no last run, a value that is not known)
  stands last in both directions.
- **Searching:** the field in the line on top finds the rows that have every word of it somewhere - in the name, the
  description, the marks, the triggers, a value. *regen markise* finds the program named "Markise" that the variable
  "Regen" triggers.
- **Filtering by column:** the funnel button beside the search (*Column filters*) opens a line of filters under the
  labels; it is marked while a filter is set and the line is closed. Each field of the line narrows the list by its own column ("contains"). The
  **State** of the programs and the **Type** of the variables are lists to choose from. Search and filters work
  together; the count at the right then says how many of the rows are shown (*3 of 12 programs*). When nothing is
  left, the list says so and **Clear filter** empties the search and all fields.
- **Column widths:** a column's right edge in the label line can be dragged; a double click on it fits the column to
  its content. The columns keep their places when the list is sorted or filtered.
- **In a narrow window** the list leaves out columns instead of scrolling sideways: first the description, then the
  last run (of a variable: when it was last written), the marks and the next time (the channel, the marks, the number
  of programs and the type). The name, the value, the switch and the buttons always stay. On a phone every row is a
  card of two lines; the search stays, the filters and the sorting are not drawn there.
- **The address keeps it:** sorting, search and filters are part of the page's address
  (`#/variables?sort=-value&q=regen&f.type=number`), so a reload shows the same rows in the same order, a bookmark or
  link opens the list that way, and the browser's back returns to it from a program. Each of the two lists remembers
  its own while the page is open.

### <a id="program-marks"></a>Marks in the list
The column **Marks** says what to mind about a program:

- *n writes refused* - the system refused write commands of the program; the mark names the last one;
- *script* - the program holds a script, which is never run;
- *no location* and *clock not set* - a [time module](#time) cannot trigger;
- *internal* - an internal program.

When a program has several marks, the most important one is shown with the number of the others beside it (*+2*); the
text at the pointer names them all.

### <a id="triggers"></a>When a program runs
Every condition line has a **trigger**. It only decides **when** the program checks its conditions; it is not part of
the condition.

| Trigger | The program is checked … |
| --- | --- |
| **trigger when changed** | when the **truth of this one line** changes – in both directions. Not when only the value changes: with "greater than 10", 6 → 12 triggers, 12 → 15 does not, 15 → 8 does again |
| **trigger when updated** | at every report of the device and every write of the variable, also with the same value. A thermostat reports every few minutes |
| **at every change of the value** | when the value differs from the one before. The CCU does not have this trigger |
| **check only** | never. A program with only such lines does not run by itself. The exception is a [time module](#time): it triggers at its times whatever its line says |

When the program is checked it goes through **the whole chain from top to bottom** with the current values: the first
block whose condition is true is run, the later ones are not looked at. The block that runs need not be the one the
triggering line is in. When several lines of a program trigger on the same event, it is checked once.

A condition without lines is always true. A line on a value the system does not know yet (a device has not reported
since the start) is false. The first value a line gets to see does not count as a change: after a start a restored value
must not trigger a program.

### <a id="triggers-page"></a>What triggers what: the Triggers tab
The **Triggers** tab answers the question from the other side: for every system variable, every device datapoint and
every time module some program looks at, **which programs listen to it and how**. It is the CCU's *Programs* button of
a variable or a channel, for all of them at once.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/17-triggers-dark.png"><img alt="The Triggers tab" src="../screenshots/en/17-triggers.png"></picture>

- Each source has its name (a device also its datapoint and address), its **last event with the value it brought** -
  for a device the last report since the addon started, for a variable its last write - and, once a device reported
  three times, **how often it reports** (*reports about every 3 min*).
- Below it the programs, one line each: ⚡ where the line triggers the program, its mode in the CCU's words (*trigger
  when changed*, *trigger when updated*, *check only* …) and the program's name - a click opens the program. A program
  that is inactive is greyed and says so.
- **⚠ runs at every report** marks a device line that triggers on update: its program is evaluated with every report
  of the device, the same value included.
- The filter shows variables, devices or time modules only; the search finds a source by its name, datapoint or
  address and by the programs that listen to it.

The same list, for one program only, is at the end of the program's view: **What this program looks at**.

### <a id="trace"></a>Why a program ran - and why it did not: the History tab
The CCU shows a program's "last run" and nothing else. The **History** tab shows every run of every program, the newest
first, and for each what the program saw and did. One row per entry: when, which program, **what triggered it - with the
value before and after** (*Regen: dry → raining*) - and what became of it: *Then*, *Else if 1*, *Else*, *nothing ran*,
*delayed activity*, *paused*, *missed*. A click opens the entry:

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/08-history-dark.png"><img alt="The history with a run opened" src="../screenshots/en/08-history.png"></picture>

- **Every condition line with the value it saw and its result** - *true* or *false*. ⚡ marks a line that triggers. A
  line without a value (*value unknown*) is false. A line with "holds for" says since when its comparison holds. **Not
  looked at** means: a block before it ran, and the CCU does not look at the lines of the later blocks then - and such
  a "when changed" line has no remembered state afterwards, its next report triggers the program (as on the CCU).
- **Every activity with what became of it:** *sent* and, once the system has answered, *confirmed* with the time or
  *refused* with the reason; *written* for a system variable; *scheduled for* a time for a delay - and later, in the
  same place, *carried out* or *ended*, with who ended it (by hand on the schedule, a program with "end running
  delays"); *skipped* with the reason (a script, a special value, a value that is not known).
- A **delayed activity** that comes due is an entry of its own: nothing is checked again then, even if the condition
  has become false in the meantime.
- *Run without a look at the conditions* is said of a run that "Run the first 'Then'", another program or other
  software started that way.

At the top you pick a program, show only the entries in which something ran, or **only problems** (refused and skipped
activities, pauses of the loop guard, missed times), and search by program, trigger or activity. The same history, for
one program only, is at the end of the program's view.

The addon remembers the last 5000 entries of all programs together; they survive a restart of the addon and of the
system, and are kept beside the addon's state, not with the program files ([when they are written](#storage)). While it runs, the addon also keeps every
program's own last 20 entries, however much the other programs have run since - a program that runs once a day still
shows its last runs.

#### <a id="trace-not-triggered"></a>Not triggered
The most frequent question is "why did it not run?". Pick a program on the History tab (or open the program): between
the runs there are then also the notes **not triggered** - something the program looks at reported, and the program was
not evaluated. The note says why:

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/19-not-triggered-dark.png"><img alt="A run that was not triggered" src="../screenshots/en/19-not-triggered.png"></picture>

- The line triggers **when changed**, and its result (true or false) is the same as before - the value may have changed
  all the same.
- The line triggers **at every change of the value**, and the value is the same as before.
- The line is **check only**: it never triggers.
- It was the **first value** the line sees (after a start): it only notes where it stands.

Several such notes in a row with the same reason are one entry that counts (*12 times since 09:30:00*); a device that
reports every three minutes does not fill the history that way.

### <a id="else"></a>Else
**The *Else* block runs at every check in which no block before it is true** – so also when a "when changed" line goes
from true to false, and at every report of a "when updated" line while the condition is false. A program with an *Else*
therefore does something at every check. This is the CCU's behaviour and the most common surprise in programs.

One peculiarity of the CCU is kept as well: a "when changed" line in an *Else if…* that was not reached at all, because
a block before it was true, afterwards triggers at **every** write of its variable – also with the same value – until
the block before it is false again.

### <a id="delays"></a>Activities and delays
The activities of a block are carried out **in the order they are listed**. Write commands to devices go out one after
the other, on radio interfaces with a short pause between them (0.3 seconds), so that a program does not cause a burst
on air. A command the system refuses is noted on the program and not repeated.

A **delayed** activity counts from the trigger, not from the line above it. When it is due it is carried out **without
the condition being checked again**. If the program triggers again before that, the first delay stays: two triggers, two
executions.

The checkbox **"before executing, stop all running delays for these activities"** (`cancel_pending`) changes that:
before the block runs, the pending delayed activities for the **targets this block names** are removed – whichever
program scheduled them. That is why an immediate opposite command in the *Else* block ends the delay from the *Then*
block; a block that names another target ends nothing. With the checkbox and a "when updated" trigger the delay starts
anew at every report and may never run out.

Switching a program off does not end its pending delays.

### <a id="program-run"></a>Starting a program by hand
A program can be started in two ways: **with its conditions checked** (as at a trigger) or **only the first *Then* block
without checking** – that is "Start" on the CCU, and it runs an inactive program too. The activity "run a program" has
the same two ways (`run` with `mode: check` or `mode: then`).

### <a id="dry-run"></a>Dry run: what would happen?
**Dry run…** in the *Run ▾* menu of a program's view shows what the program would do - **without doing it**. Nothing is sent, written or
scheduled, no running delay is ended, and the program remembers nothing of it; the [History](#trace) gets no entry.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/14-dry-run-dark.png"><img alt="The dry run of a program" src="../screenshots/en/14-dry-run.png"></picture>

- **Now, as everything stands:** the program is evaluated with the current values. You see every condition line with
  its value and result, the block that would run, and for each activity what it would do: *would be sent*, *would be
  written*, *would be scheduled for* a time, *skipped* with the reason.
- **Simulate a trigger - "if line … reported":** pick a condition line and a value. The dry run first says **whether
  that report would trigger the program at all** - by the line's mode and the state it remembers (*would not trigger*,
  with the reason as in the History) - and then what the program would do with that value. A time module takes no
  value: it is tried as if it fired now.

The dry run works for an inactive program too: an imported program can be looked at before you switch it on. A program
that would run another one only says so - the other one is not evaluated with it.

### <a id="editor"></a>Editing a program
**New program** above the list opens the editor on an empty program; **Edit** on a program's view opens it on that
program, **Copy** in its *More ▾* menu on a copy of it (named "… (copy)", inactive until you switch it on), and **Delete…** there removes the program
after a question - a program other programs run or switch cannot be removed, and its earlier versions stay in the
history. Nothing is stored before **Save**; leaving the editor with unsaved changes asks first. Saving never runs a
program. **Source** opens the program as text instead: see [The source editor](#source).

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/03-editor-dark.png"><img alt="The editor" src="../screenshots/en/03-editor.png"></picture>

The editor has the CCU's layout: the name, the description and the properties (*active*, *visible*, *operable*,
*internal*, *evaluate at system start*), then *Condition: If…* with its lines and *Activity: Then…* with its
activities, then every *Else if…* and the *Else…*. **Add "Else if…"** and **Add "Else…"** add rules; a rule is moved
with its arrows, removed, or **copied** - the copy becomes the *Else if…* right after it.

What is wrong is said in the line below the row it concerns **while you type**, with the reason: a device or datapoint
not chosen yet, a text where a number belongs, a variable that is gone. A program with such a place is not saved;
*Save* says how many there are. Below the rules the editor adds hints where a program will do something its author may
not expect - for example that *Else* runs at every report of a device when a line triggers on update.

#### <a id="editor-lines"></a>Condition lines
A line is on a **device** (one datapoint of a channel), a **system variable** or a **time control**, compares it and
has a trigger mode. Lines that trigger the program are marked ⚡.

- **Add a line** adds one to a group; **Add a group of lines** starts another group. Inside a group the lines are
  joined by *AND* or *OR*, the groups by the other or the same - two levels, as on the CCU.
- The comparison offers what the value can do: *is* and *is not* for a logic value, a list entry or a text; for a
  number also *greater than*, *less than* …, *in the range* (from … to less than …) and *outside the range*.
- The value is entered as its datapoint or variable asks: a choice for a logic value, a list or an enumeration, a field
  with the unit for a number.
- **not** negates the line: it is true when the comparison is not.
- The trigger mode is the CCU's: *trigger when changed*, *trigger when updated*, *check only*, and *trigger at every
  change of the value* (see [When a program runs](#triggers)).
- **⋯** opens the line's further options: *for at least …* (see [Beyond the CCU](#additions)).
- A line is **dragged by its handle ⠿** to another place - in its group, in another group or in another rule - or moved
  one place with its arrows; ✕ removes it. A group whose last line went is gone too.

#### <a id="editor-devices"></a>Choosing a device
The button with the device's name opens the picker: every channel of the system by name, with its device, type, room
and address. The search looks at all of them; the three filters narrow the list to a room, a device type or an
interface. A click on a channel chooses it; the datapoint is chosen in the list beside the button - a condition line
offers the datapoints that can be read, an activity those that can be written. A device this system does not have (a
program imported from another CCU) stays in the program by its address, and its datapoint is typed.

The picker **lists only the channels that can do what it is opened for**, by the datapoints the devices describe: for a
condition line the channels with a datapoint to look at, for an activity those with one to write, for
[Several values](#values) those that take several values (a [form](#forms), or at least two writable values that are no
button press), for a [Display](#display) only displays, for a computed value's input the channels with a number. Above
the count it says so and how many other channels are not listed. A channel the system could not describe is listed: nothing
is known against it.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/10-picker-dark.png"><img alt="The device picker" src="../screenshots/en/10-picker.png"></picture>

#### <a id="editor-activities"></a>Activities
An activity writes a **device** datapoint or a **system variable**, or runs or switches another **program**
(*evaluate*, *run the first "Then"*, *switch on*, *switch off*). The value is a fixed one, or the current value of a
variable or of another datapoint. Each activity is done *immediately* or *delayed by* a number of seconds, minutes or
hours, counted from the trigger, or delayed *at random*; **⋯** opens its further options, *on for …* and the random
delay's longest time (see [Beyond the CCU](#additions)). **End running delays for these targets first** is the CCU's checkbox of the block (see
[Activities and delays](#delays)). Activities are dragged or stepped like lines, also into another rule. An imported
script stays in its place as text and can only be removed; an activity with one of the CCU's special values is skipped
until it gets a value here.

#### <a id="editor-time"></a>Time control in the editor
A time line opens a form: how it **repeats** (once, at an interval, daily, weekly, monthly, yearly), **when** on its day
(a time of day, all day, or the sun with an offset in minutes), whether it is a **point or a range** and how long the
range lasts - for the sun also a point in time and a twilight (see [Beyond the CCU](#additions)) -, and its validity (*valid from*, *valid until* - a date without a time includes that day -, a number of
times). The form says the module in words and lists **the next times** it would fire at, with the system's location and
clock, while you fill it in. What the fields mean exactly is in [Time modules](#time).

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/13-time-dark.png"><img alt="A time control in the editor" src="../screenshots/en/13-time.png"></picture>

### <a id="source"></a>The source editor: a program as text
**Source** in the *More ▾* menu of a program's view opens the program as the text of its [file](#file-program): the same
program, edited by typing instead of in rows. Both editors work on the same program - what one saves the other shows.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/20-source-dark.png"><img alt="The source editor" src="../screenshots/en/20-source.png"></picture>

- **Checked while you type:** what is wrong is marked at its line and said above the text, with the line's number - a
  click on it goes there. What is no YAML at all the editor notices by itself; everything else - a key the format
  does not know, a missing `trigger:`, a variable that is gone - the addon checks a moment after you stop typing,
  exactly as it does at a save.
- **Save** (or Ctrl+S) is a save like any other: the text is checked, also against the devices' own descriptions,
  nothing runs, and it becomes **a new [version](#versions)**. A text with a mistake is not saved. The file is always
  written in the addon's own form - the fixed order of keys, its quotes, the devices' names as comments - so after a
  save the editor shows that form: **comments of your own are not kept**; for remarks that should stay there is
  `note:`. The format is described under [Files](#file-program), its limits under
  [Editing files by hand](#file-rules).
- **Versions and differences** shows the program's versions beside the text. A click on one compares it line by line
  **with the text in the editor** - with the newest version chosen that is exactly what you changed and did not save
  yet - or shows what that version changed. **Take into the editor** puts a version's text into the editor; nothing is
  saved by that, and "undo" takes it back.
- **Dry run…** tries the program as it is saved (see [Dry run](#dry-run)); with changes that are not saved it waits
  for the save.
- **Changed in the meantime:** if the program is saved somewhere else while you edit it - in the other editor, in
  another browser, by an import - your save is held and nothing is written. The editor says so and compares your text
  with what is saved now; saving once more then writes your text, as a version after the other one. A text you did not
  change simply follows.
- Leaving the editor with changes that are not saved asks first.

The usual keys work: Ctrl+Z and Ctrl+Y (undo, redo), Ctrl+F (search and replace), Tab and Shift+Tab (indent); to leave
the text with the keyboard press Esc, then Tab. On a phone the text scrolls sideways instead of wrapping. The source
editor edits programs that exist; a new one is made with **New program** or **Copy**.

### <a id="start"></a>After a system start
A CCU checks every active program once when it starts. Here each program has its own switch for that, **evaluate at
system start** (in the editor's properties; `at_start` in the file - the program's view lists it under *Properties*
when it is on): it is on for programs imported from a CCU - the import report names them - and off for programs made
here.

- Once after every start of the **system**, not at a restart or an update of the addon, every active program with the
  switch on is checked with its conditions: the first block that is true runs, otherwise "Else". The run is marked
  *system start*.
- A program without conditions runs its "Then". A program that has only time modules runs its "Else" unless the
  moment lies in one of its ranges. Programs with scripts and inactive programs take no part.
- The addon waits until it has read the values of the devices the programs use and the clock of the system is set -
  five minutes at most; then it checks with what it knows (a line on a value it does not know is false).
- The check also is where every *trigger when changed* line starts from: a value that arrives later and leaves the
  line as it was does not trigger.
- What the programs switch then goes out one command after the other with the [pause](#pacing) between two, like
  every write - a start is no burst on the radio.
- [Values at system start](#start-value) are set before, and delayed activities that were pending when the system
  went down are kept if they are still in the future.

Switch it off for a program that must not act after a power cut - or guard it the way it was done on the CCU, with a
variable that is true for the first minutes after a start.

### <a id="differences"></a>What differs from the CCU
| On the CCU | Here |
| --- | --- |
| A program is run once when it is first saved and when it is switched on | saving and switching on never run anything |
| The order of a block's activities is not guaranteed | the listed order |
| Two lines that trigger at the same moment can run the block twice | one check per event |
| Pending delays are lost at a restart | they are kept; one that came due while the addon was stopped is dropped, not caught up |
| A program that writes what it triggers on runs forever | after 20 runs in 10 seconds it pauses for a minute and is marked |
| "Last execution" moves even when nothing was run | the last run is the last one in which a block ran |
| A delay of 24 hours or more is stored as zero | delays have no limit |
| Two identical time modules in one program run it twice | one evaluation per instant |
| "Every *n* months" is computed wrongly in several cases | counted from the month of the begin |
| On the day of the clock change the CCU shows and stores a delay of two hours as one | a delay is a duration; a range ends at its clock time |
| Time modules run at once after the start, also on a clock that is still wrong | they wait until the clock of the system is set |

### <a id="compared"></a>How "as on the CCU" is checked
That a program behaves here as it did on the CCU is tested, not assumed. Every behaviour this guide
describes - when a line triggers, which block runs, what a delay does, when a time module fires - is
a small scenario: a program built the way the CCU's program editor builds it, and a list of writes
with their times. Each scenario was played on a real CCU logic (ReGaHss of OpenCCU 3.89.8, the
behaviour before the changes of 3.89.14) under a controlled clock, and what ran there was recorded.
With every change to the addon the same scenarios are played on its own engine - starting from the
database the CCU saved, so the import is part of the test - and the result must equal the recording.
Where the addon differs on purpose (the table above), the scenario states the difference and the
test holds the addon to it.

What has not been compared with a CCU: conditions and activities on real devices, and key presses
(the reference has no radio); these follow the same rules as system variables.

### <a id="additions"></a>Beyond the CCU
A few things users of a CCU keep building by hand are part of a program here. In the editor they are behind the
**⋯** button of a condition line or an activity (*More options*) - the row then says below it what is set - and in
the form of a time control; in the program's file (see [Programs and variables as files](#files)) they are the fields
named here.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/12-options-dark.png"><img alt="A line's further options: holds for" src="../screenshots/en/12-options.png"></picture>

- **Holds for** - *only true once the comparison has held for at least …* in a line's options; `for: 10min` in the
  file. The line is true only once its comparison has held without a
  break for that long, and the moment that is reached **triggers the program** (unless the line is *check only*). When
  the comparison ends, the line is false at once. *Window open for ten minutes: turn the heating down* is one line,
  without a delay that would fire although the window was closed again in between. The count survives a restart of the
  addon.
- **A random delay** - *at random* as an activity's timing, the shortest delay beside it, the longest in its
  options; `after: 5min`
  with `after_up_to: 30min` in the file: delayed by some time between the two, drawn anew at every run. Without a
  shortest delay it starts at nothing. For a presence simulation.
- **On for** - *on for …* in the options of an activity that writes a fixed value to a device; `on_for: 5min` in the
  file: the channel's on-time (`ON_TIME`) is sent together
  with the value, in one command, and the device switches back by itself. On the CCU this takes two lines and a delay of
  a second. The channel must have the datapoint `ON_TIME`; the editor says so when it has not.
- **An astro point** - *a point in time* instead of a range in the form of a time control with the sun; `point: true`
  in the file: once, at sunrise or sunset shifted by its `offset`
  (*20 minutes before sunset*), instead of a range. With `twilight: civil` (or `nautical`, `astronomical`) the dawn and
  the dusk take the place of sunrise and sunset, for points and ranges alike (*Sunrise and sunset are* in the form).
- **The sun's position** - the [system values](#system-values) `sun-azimuth` and `sun-elevation`.
- **Several values of a channel in one command** - the activity [Several values](#values), with [forms](#forms) for
  signal lights, sounds, sirens, coloured lights and blinds with slats.
- **A display's lines** - the activity [Display](#display) for the HmIP-WRCD, the HM-Dis-WM55, the HM-Dis-EP-WM55 and
  the homebrew e-paper displays HB-DIS-EP-42BW and HB-DIS-EP-75BW, with a preview.
- **Calling a web address** and **waking a machine** - the activities [Webhook](#webhook) and
  [Wake-on-LAN](#wake).
- **Running a program of the system** - the activity [Command](#command), in place of a script with `system.Exec`.

### <a id="values"></a>Several values in one command
Some devices take several values **together**: a coloured signal light its colour, its brightness and how it blinks; a
blind its height and the position of its slats; a sound its file, its volume and its length. Written one after the
other, the device may ignore one of them or show something in between. The activity **Several values** writes them in
**one command**.

In the editor choose the channel, then **the values**: the form lists the channel's writable datapoints as the device
itself describes them - a choice for a list of entries, a field with its limits for a number - and the ticked ones are
sent. In the file an entry of a list is written by its **name** (`COLOR: RED`), a number as a number, a logic value as
`true` or `false`:

```yaml
name: Flurlicht rot
rules:
  - when:
      all: []
    then:
      - channel: HmIP-RF/000855699C1234:8
        values:
          COLOR: RED
          LEVEL: 0.5
          DURATION_UNIT: S
          DURATION_VALUE: 10
```

The values are **checked twice against the device's own description**: when the program is saved, and again each time
the command is sent. A datapoint the channel does not have, one that cannot be written, a number outside its limits or
an entry the list does not have is **said and not sent** - on the page when saving, in the [history](#trace) and on the
program when sending. So a device whose firmware changed its datapoints shows as an error, not as a light that stays
dark. A channel the system does not know (a device that is not there yet) can be written by naming the datapoints; it
is checked once the device is there.

An imported CCU program that sets such a device with a finished text (`COMBINED_PARAMETER`) is imported as it is and
sent as it was; the [forms](#forms) can convert it.

### <a id="forms"></a>Forms for lights, sounds, sirens and blinds
For five kinds of channels the values are not ticked datapoint by datapoint: the editor opens a **form** made for the
channel. It is chosen by the **type of the channel**, offers what the device's own description lists, and writes the
same values - the file looks exactly as above, and **All datapoints…** in the form opens the plain list with what is
set (and **Form…** there leads back).

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/04-form-dark.png"><img alt="The form for the sound of an HmIP-MP3P" src="../screenshots/en/04-form.png"></picture>

| Channel | The form | Datapoints it writes |
| --- | --- | --- |
| **Signal light** - the coloured light of a HmIP-BSL, the light of a HmIP-MP3P (`DIMMER_VIRTUAL_RECEIVER` with a colour) | the colours to click, the brightness, the behaviour (on, blinking, flashing, billowing - where the device has it), *for* a duration, a ramp | `COLOR`, `LEVEL`, `COLOR_BEHAVIOUR`, `DURATION_VALUE` + `DURATION_UNIT`, `RAMP_TIME_VALUE` + `RAMP_TIME_UNIT` |
| **Sound** - HmIP-MP3P (`ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER`) | the sound file, the volume, repetitions, a duration, a ramp | `SOUNDFILE`, `LEVEL`, `REPETITIONS`, `DURATION_…`, `RAMP_TIME_…` |
| **Siren** - HmIP-ASIR (`ALARM_SWITCH_VIRTUAL_RECEIVER`) | the sound and the light from the siren's lists, and for how long - all three are always sent | `ACOUSTIC_ALARM_SELECTION`, `OPTICAL_ALARM_SELECTION`, `DURATION_VALUE` + `DURATION_UNIT` |
| **Coloured light** - HmIP-RGBW, a DALI gateway (`UNIVERSAL_LIGHT_RECEIVER`) | a colour by hue and saturation **or** a colour temperature, the brightness, a ramp, a duration, an effect | `HUE` + `SATURATION` or `COLOR_TEMPERATURE`, `LEVEL`, `RAMP_TIME_…`, `DURATION_…`, `EFFECT` |
| **Blind with slats** - HmIP-BBL, HmIP-FBL, HmIP-DRBLI4 (`BLIND_VIRTUAL_RECEIVER`) | the height and the position of the slats, together | `LEVEL`, `LEVEL_2` |

A brightness, a volume, a height are entered in percent and stored as the device takes them (`LEVEL: 0.5` for 50 %).
A duration is a number with its unit from the device's list (`DURATION_VALUE: 10`, `DURATION_UNIT: M` for ten
minutes). What is not ticked is not sent: the device keeps what it has or uses its own default. A value the form has
no field for (set in the plain list) is kept and named below the form.

**A blind's slats** move only together with the height: the form always sends both. A slat position alone is taken
by the devices and ignored.

**From a CCU:** a program that sets such a channel with a finished text (`COMBINED_PARAMETER`, for example
`L=50,C=4,DV=10,DU=1,CB=1`) is imported as it is and sent as it was. Where the text can be read whole, the editor says
it in words below the activity and offers **Convert into a form**: the activity then writes the same values as
datapoints (the brightness 50 %, the colour number 4 by its name, ten minutes, the behaviour number 1 by its name).
A text with a part the page does not know stays as it is.

**How far this is tested:** the forms are built and tested against the devices' own descriptions (HmIP-BSL 1.0.2 and
2.0.2, HmIP-MP3P 1.0.26, HmIP-ASIR 1.2.16, HmIP-RGBW 1.0.52, HmIP-BBL 1.6.2) on a simulated system - **not yet seen on
the devices themselves**. If a device does not do what its form says, the plain list of datapoints and the imported
text still work as before; please report it.

### <a id="display"></a>Displays: HmIP-WRCD, HM-Dis-WM55, e-paper
The activity **Display** sets what a display shows, in one command, for the displays a CCU program can write: the
HmIP-WRCD (here), the HM-Dis-WM55, the HM-Dis-EP-WM55 and the homebrew HB-DIS-EP-42BW and HB-DIS-EP-75BW (see
[Status displays and e-paper](#display-submit)). The picker offers the displays only; the composer has what the
display chosen offers.

The wall remote with a display (HmIP-WRCD) shows **five lines**, each with a text, an icon or both, and can play a
signal tone with them. The activity **Display** composes that: choose the display's channel, then for each line the
text, the icon from the display's own list, where the text stands (left, centred, right) and whether the line is
inverted (white on black). A **preview** follows what you type - it comes close to the display, it is not its exact
picture (the icons are stand-ins). A line with neither text nor icon is not sent: the display keeps what that line
shows. Below the lines: the **signal tone** (one of the display's eight), how often it is repeated and the pause
between two.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/11-display-dark.png"><img alt="Composing an HmIP-WRCD's display" src="../screenshots/en/11-display.png"></picture>

```yaml
name: Fenster melden
rules:
  - when:
      all: []
    then:
      - display: HmIP-RF/000A1B2C3D4E11:3
        lines:
          - text: "Fenster offen"
            icon: WINDOW_OPEN
          - text: "{var:fenster-kueche}"
            align: LEFT
          - {}
          - text: "seit {time}"
            color: WHITE
            background: BLACK
        sound: EVENT
        repetitions: 2
        interval: 10
```

In the file a line has `text`, `icon`, `align` (`LEFT`, `CENTER`, `RIGHT`; left out: centred), `color` and `background`
(`BLACK`, `WHITE`; left out: a black text on a white line); `- {}` is a line that is left as it is. `sound` is the
signal tone (`LOW_BATTERY`, `DISARMED`, `INTERNALLY_ARMED`, `EXTERNALLY_ARMED`, `DELAYED_INTERNALLY_ARMED`,
`DELAYED_EXTERNALLY_ARMED`, `EVENT`, `ERROR`), `repetitions` 0 to 14 or 15 for "without end", `interval` the seconds
between two (5 to 80 in steps of 5).

The whole display goes to the device in **one command**, as the text a CCU writes into the channel's
`COMBINED_PARAMETER`. When the program is saved, the channel is checked: it must be a display, and its lists must have
the icons and the tone that are named. Delays, "end running delays" and the dry run work as for any activity; the
[history](#trace) shows the lines as they went out.

**From a CCU:** a program that sets a display with the CCU's finished text is imported as it is and sent as it was;
where the text can be read whole, the editor says it in words and offers **Convert into a form**, which makes a
*Display* activity of it. The CCU's "reset the display" text stays as it is.

**How far this is tested:** built and tested against the description of a HmIP-WRCD (firmware 1.4.6) and the text a
CCU writes for it, on a simulated system - **not yet seen on the device itself**. Please report what a real display
does differently. One thing in particular: the tones are numbered as the device describes them; the CCU's own page
names *armed, at home* and *armed, away* (and their delayed forms) the other way round, so a display may play the one
for the other.

#### <a id="display-submit"></a>Status displays and e-paper
The **HM-Dis-WM55** (status display, colour), the **HM-Dis-EP-WM55** (e-paper status display) and the homebrew e-paper
displays **HB-DIS-EP-42BW** (and its -MAINS variant) take their content as the CCU's string of bytes in the datapoint
`SUBMIT`. The composer offers what the CCU's own dialog for each of them offers:

| Display | Lines | Characters | A line | Signal |
| --- | --- | --- | --- | --- |
| HM-Dis-WM55 | 6 | 12 | its own text or one of the 20 texts the device keeps, a colour (white, red, orange, yellow, green, blue), one of 12 icons | - |
| HM-Dis-EP-WM55 | 3 | 12 | its own text or one of the 10 texts the device keeps, one of 9 icons | a tone (6), its repetitions and the pause (10 to 160 s), a flash (red, green, orange) |
| HB-DIS-EP-42BW | 10 | 16 | its own text or one of the 20 texts the device keeps, one of 27 icons | - |

The **texts the device keeps** are set in the device's own settings (`TEXTLINE_…`, with Homematic Manager); a line
shows one by its number. A line with neither text nor icon **is empty** on these displays (they are written whole). In
the file the display names its kind: `kind: HM-Dis-WM55` (or `HM-Dis-EP-WM55`, `HB-DIS-EP-42BW`), a line has `text`
or `preset` (the number of a kept text), `icon` and on the HM-Dis-WM55 `color` (left out: white); the HM-Dis-EP-WM55
has `sound` (`LONG`, `LONG_LONG`, `LONG_SHORT`, `LONG_SHORT_SHORT`, `SHORT`, `SHORT_SHORT`), `repetitions`, `interval`
and `flash` (`RED`, `GREEN`, `ORANGE`). The icons are named `LAMP_OFF`, `LAMP_ON`, `PADLOCK_OPEN`, `PADLOCK_CLOSED`,
`ERROR`, `EVERYTHING_OKAY`, `INFORMATION`, `NEW_MESSAGE`, `SERVICE_MESSAGE` on all of them, then `SIGNAL_GREEN`,
`SIGNAL_YELLOW`, `SIGNAL_RED` on the HM-Dis-WM55, and `GARAGE`, `SHUTTER`, `SHUTTER_UP`, `SHUTTER_DOWN`, `UP`, `DOWN`,
`FROST`, `WARNING`, `FAULT`, `BELL`, `CALENDAR`, `THERMOMETER`, `BATTERY`, `RADIATOR_HORIZONTAL`, `RADIATOR_VERTICAL`,
`BATHTUB`, `WATER_TAP`, `SPRINKLER` on the HB-DIS-EP-42BW.

The **HB-DIS-EP-75BW** has no dialog on the CCU either: it takes its command as the bytes it understands, typed as the
CCU writes them (`raw: 0x02,…,0x03` in the file, comma-separated, `0x02` first and `0x03` last). The command goes out
as it is.

**The characters:** these displays show plain ASCII and `Ä Ö Ü ä ö ü ß & =`; their bytes for `[ # $ { | } ] ' _ ~`
stand for those, so these cannot be typed - the editor says so. The command is sent like the CCU's own, with
`setValue` on `SUBMIT`; the program's channel must take `SUBMIT`. Placeholders work as on the HmIP-WRCD, cut at the
display's width.

**From a CCU:** a program that writes such a string into `SUBMIT` is imported as it is and sent as it was; where it
can be read whole, the editor says it in words and offers **Convert into a form**.

**Not here:** the HB-RC-12-EP and HB-RC-4-Dis-TH remotes have no datapoint a program can write - their texts are
device settings, set with Homematic Manager.

**How far this is tested:** built from the CCU's dialogs and the devices' descriptions and tested on a simulated system
(the HM-Dis-WM55 as a CCU describes it) - **not yet seen on the devices themselves**. Please report what a real display
does differently.

#### <a id="display-text"></a>What a text can hold
The HmIP-WRCD shows **16 characters** of a line (the others: see the table above). It knows the letters, digits and signs of plain ASCII and `Ä Ö Ü ä ö ü
ß`; a comma, an equals sign and curly brackets cannot be shown (they are the device's own separators) - the editor says
so. In their place the device has no character for `[ ] # $ | _`: typed, they show as `Ä & Ö Ü ö ß`.

A text can take **placeholders**, filled in when the activity runs: `{value}` (the value that triggered the run),
`{var:<key>}` (a system variable's value - its key is the name of its file), `{program}`, `{trigger}` and `{time}`.
What a placeholder brings is cut at the display's width, and a character the display cannot show becomes a blank; a
secret (`{secret:…}`) is never shown on a display.

### <a id="webhook"></a>Webhooks
The activity **Webhook** calls a web address: it tells another service that something happened - a notification
service, a chat, a device with a web interface, another home automation. On a CCU this takes a script with `wget` or
`curl`; here it is a form:

- **Method** - GET, POST or PUT - and the **address**, `http://…` or `https://…`. Addresses on the system itself
  (`127.0.0.1`) are allowed: that is how another addon is reached.
- up to eight **headers** (name and value);
- for POST and PUT a **body** of the kind *JSON*, *form* or *text* - the kind sets the `Content-Type` (a header of that
  name replaces it) and how placeholders are put in;
- **do not verify the certificate**, for a device on the home network that signs its own certificate. Without it an
  `https` address must show a certificate the system trusts.

A call waits at most **ten seconds** for the answer. The answer's content is **never read**: a status from 200 to 299
counts as done, anything else as failed - a program cannot react to what a server says. A connection that cannot be
made is tried **once more**; an answer, whatever it says, and a timeout are not. A redirect is followed on the same
host only.

Calls go out **beside the programs**, at most four at a time: a slow server never delays a program or another
activity. When a hundred calls are waiting, further ones are dropped, and the history says so. A delayed webhook is a
[pending delay](#schedule-delays) like any other: it can be ended, by hand or by "stop all running delays" of a block
that names the same address.

The [history](#trace) shows for each call whether it was answered, the **status code** and how long it took; a failed
call is counted on the program like a refused write command. A [dry run](#dry-run) calls nothing.

#### <a id="webhook-placeholders"></a>Placeholders
In the address, in the headers' values and in the body these stand for a value - a fixed set; everything else in
braces stays as it is, so a JSON body needs no escaping:

| Placeholder | Stands for |
| --- | --- |
| `{program}` | the program's name |
| `{trigger}` | what triggered the run: the name of the variable or of the program that ran this one, a device's datapoint as `Interface/ADDRESS:CHANNEL/PARAMETER`, or `time`, `held`, `start`, `user`, `outside` |
| `{value}` | the value the trigger brought (`true`, `21.5`, a text; nothing when it brought none) |
| `{time}` | the time of the run, like `2026-11-22T16:30:00+01:00` |
| `{var:key}` | the current value of the system variable with that key |
| `{secret:name}` | a [secret](#secrets) from the settings |

A value is put in **so that it fits where it stands**: percent-encoded in the address and in a *form* body, as the
inside of a JSON string in a *JSON* body (write `"text": "{program}"` with the quotes, `"value": {value}` without for a
number), unchanged in a *text* body, and without line breaks in a header. A delayed webhook takes `{value}` from the
trigger that scheduled it, and `{time}` and `{var:…}` from the moment it is carried out.

In the file:

```yaml
name: Tür melden
active: true
rules:
  - when:
      all:
        - all:
            - variable: haustuer-offen
              is: true
              for: 5min
              trigger: change
    then:
      - webhook: "https://ntfy.example.org/zuhause"
        method: POST
        headers:
          - name: Authorization
            value: "Bearer {secret:ntfy-token}"
        body_type: text
        body: Die Haustür ist seit fünf Minuten offen ({time}).
      - wake: "AA:BB:CC:00:11:22"
```

### <a id="wake"></a>Wake-on-LAN
The activity **Wake-on-LAN** switches on a computer, a NAS or a television that listens for it: it sends three
*magic packets* with the machine's **hardware address** (MAC, `AA:BB:CC:DD:EE:FF`) to UDP port 9. Without anything
else they go to the local network (`255.255.255.255`). To reach a machine in **another network** give that network's
broadcast address (*through*, like `192.168.2.255`; `broadcast:` in the file) - the router must let such packets pass.

Nothing answers a magic packet: the history says that the packets were sent, not that the machine woke up. The machine
must have Wake-on-LAN switched on (in its firmware and its network adapter) and be connected by cable; most do not wake
over Wi-Fi.

### <a id="command"></a>Commands
The activity **Command** runs a program of the system - what a script did with `system.Exec` on a CCU: fetch a value
with `curl`, call a script of your own, hand a value to another tool. Two things differ from the CCU, on purpose:

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/05-command-dark.png"><img alt="A command" src="../screenshots/en/05-command.png"></picture>

- **A command never holds up another program.** On a CCU a `system.Exec` that waited stopped every program until it
  came back. Here commands run beside the programs, at most four at a time; when fifty are waiting, further ones are
  dropped, and the history says so.
- **A command has the addon's rights, and no more.** It runs as the user the addon runs as - not as root, and there
  is no way to get more: no `sudo`, no helper. It can read most of the system, reach the network, and write below
  `/usr/local/addons/logic/`, `/tmp` and `/var/tmp`; it cannot change the system's settings, write to another addon's
  files, restart a service or reboot. A command that needs root fails, and the history says why.

Only **administrators** see this page at all, so only they make and change commands.

**What is run** is, without anything else, a **list**: the program, then its arguments, one per row. No shell reads
it: every argument is handed to the program exactly as it stands - a blank, a quote or a `;` in it means nothing. A
program named without a directory (`curl`) is looked for in `/usr/local/sbin`, `/usr/local/bin`, `/usr/sbin`,
`/usr/bin`, `/sbin` and `/bin`.

With **run a line through the shell** the command is one line for `/bin/sh` instead - pipes, redirections and
several commands work as in a terminal. The editor marks such a command, because a line is interpreted: take care what
you write into it. An imported `system.Exec` is such a line, so it runs as it was written.

**What becomes of it:**

- **Ended after** - a command may run for ten seconds unless you give it more, up to 600 (ten minutes). When the
  time is over it is ended, with everything it started. The same happens to what a command leaves running in the
  background when it ends itself: nothing stays behind.
- **The following activities wait** - the rest of the block goes on when the command has ended (also when it
  failed), and delays in the rest count from then. Only this block waits: other programs, and this program when it is
  triggered again, run meanwhile. Without it the command runs in the background and the block goes on at once. New
  commands run in the background; imported ones wait, as on the CCU. A command that is itself delayed never makes the
  block wait.
- **Output into** a system variable - what the command printed (its standard output), without blanks and line breaks
  around it: into a *string* as it is (the first 4000 bytes), into a *number* when it is one (`21.5`, not `21,5`),
  into a *logic value* when it is `true`, `false`, `1` or `0`. The output is written only when the command ended with
  the exit code 0; an output the variable does not take is said in the history. There is no way to pick a value out
  of JSON here - `jq` in the command does that (`curl -s … | jq -r .temperature` as a shell line).
- **Exit code into** a number variable - 0 when all went well, the program's own code otherwise, and **-1** when it
  could not be started or was ended at its timeout. A program can react to it like to any variable.

The [history](#trace) shows for each command the line **as it was run**, with the values put in (a secret stays
`{secret:name}` there), how long it took, the beginning of its output, and for a failure the exit code and what the
program wrote as its error. A failed command is counted on the program like a refused write command. A
[dry run](#dry-run) runs nothing. A delayed command is a [pending delay](#schedule-delays) like any other. When the
addon is stopped, running commands are ended; the rest of a block that waited for one is not made up afterwards.

#### <a id="command-values"></a>Values in a command
An argument is a **text**, or the **value of a system variable** or of a **device's datapoint**. A value is always
**one argument**, whatever it holds - a text variable that says `a b; reboot` arrives as that one text and is never
run. For a value you choose how it is written:

| Value | Written as |
| --- | --- |
| a number | as it is (`21.5`, `3`), or with a fixed number of decimals, 0 to 6 (`format: ".1"` in the file) - always with a point and without the unit |
| a logic value | `true` or `false`, or `1` or `0` (`format: "01"`) |
| an entry of a value list | its name, or its number counted from 0 (`format: "index"`) |
| a text | as it is |

A **text** argument can hold the [placeholders](#webhook-placeholders) a webhook has - `{program}`, `{trigger}`,
`{value}`, `{time}`, `{var:key}`, `{secret:name}` - anywhere in it: `--title=Alarm {program}` stays one argument. The
program itself (the first row) is written out.

With a **shell line** the values are the line's positional parameters: the first is `"$1"`, the second `"$2"` -
write them with the double quotes. Placeholders in the line are put in as **one quoted word** each, so a value never
becomes a second command; do not put quotes of your own around a placeholder.

**What the system has.** The addon brings no programs of its own: a command uses what openccu-lite has, the same on
every hardware. Among others: `curl`, `wget`, `jq`, `awk`, `sed`, `grep`, `cut`, `tr`, `bc`, `date`, `nc`, `openssl`,
`sqlite3`, `logger`, `tclsh` and the other BusyBox tools. The files of **other addons** are closed to everybody but
that addon, so their programs cannot be run - `mosquitto_pub` of the Mosquitto addon, for instance, does not start.
The exception is the *Tools* addon, whose tools are there for everyone: name them by their full path in
`/usr/local/addons/tools/bin/` (`socat`, among others).
What needs root does **not** work: `ether-wake` and `ping` (use the activity [Wake-on-LAN](#wake)), `reboot`, `mount`,
changes below `/etc` or `/usr/local/etc`. There is no Python.

A script of your own belongs into the addon's data folder (`/usr/local/etc/config/addons/logic/`), for example
into a folder `scripts` there: it stays there when the addon is updated and is part of the system's
backup. The addon's user must be able to read and run it.

In the file:

```yaml
name: Wetter holen
active: true
rules:
  - when:
      all:
        - all:
            - variable: anwesend
              is: true
              trigger: change
    then:
      - command:
          - "/usr/bin/curl"
          - "-s"
          - "--max-time"
          - "8"
          - "https://wetter.example.org/aussen?key={secret:wetter-key}"
        wait: true
        output: aussentemperatur
        exit_code: wetter-fehler
      - command: "df /usr/local | tail -n 1 | tr -s ' ' | cut -d ' ' -f 5 | tr -d '%'"
        shell: true
        output: speicher-belegt
      - command:
          - "/usr/local/etc/config/addons/logic/melden.sh"
          - variable: aussentemperatur
            format: ".1"
          - device: HmIP-RF/000A1B2C3D4E01:1/STATE
            format: "01"
        timeout: 1min
        after: 5s
```

A command is a list below `command:` - texts in quotes, a value as `variable:` or `device:` with an optional
`format:` - or, with `shell: true`, a line, whose values are listed below `args:`. `timeout:`, `wait: true`,
`output:` and `exit_code:` are what becomes of it.

**How far this is tested:** built and tested on Linux against real programs (arguments, quoting, timeouts, output
limits), and checked on a Raspberry Pi 4 with openccu-lite 2.0.0-rc.2 - what the addon's user can run and write is
what this section says.

### <a id="not-yet"></a>What this version cannot do yet
- **Scripts** are never run. An imported program with a script stays inactive; the script is kept as text. For such
  tasks Node-RED (RedMatic), Home Assistant or ioBroker are the right tools. (A script that only runs one command is
  taken over as a [command](#command).)

## <a id="devices"></a>Devices

The area **Devices** lists every device taught in to the system: Homematic, Homematic IP and Homematic Wired in one
list, and the heating groups. It uses the words of the CCU's WebUI. Each row shows the device's picture, its name with
its description below, the type description, room, function and state. A device without a name is shown as the WebUI
shows it, by type description and serial number, such as "HmIP-RFUSB 00000000000007". Names, rooms and functions come
from the system; when they change there, the list shows it at once, without a reload. A room assigned to a channel is
shown with its device.

A row also says what Logic itself keeps for the device: **Helper** when a [device helper](#helpers) counts one of its
channels (the tooltip names it, the mark leads to its variable), and the number of
[system variables assigned](#variables) to its channels. The device's page lists them under their channel, with their
current value and a link to each. It also lists the [programs that use the device](#program-list-device); "Show in the programs" opens the
program list narrowed to it.

The search field finds devices by name, type description, serial number, description, room and function; several
words must all match. "Room: all" and "Function: all" narrow the list to one room or one function. "By room" groups
the devices by room, a device in each of its rooms, devices without a room last; "List" switches back.

What you choose is in the page's address: a bookmark or a reload shows the same selection. "Set" (on a phone, the
name) opens the device's page with its picture, room, function, state and its settings (see
[Set a device](#device-settings)). There "✎" next to the name renames the device (Enter applies, Esc cancels), and the
room and the function are chosen right there; the channels follow (a channel with a name of its own keeps it). The
notice that confirms such a change, like the one after "Done" in the inbox or an assignment in the list, has "Undo".
Below the settings the page lists the device's [direct links](#links), each leading into the link editor;
"Show in the links" opens the link list with the device's links.

The keyboard: "/" puts the cursor into the search field. Enter in it opens the device when exactly one matches, and
otherwise moves to the first one found; Enter on a name opens it. Esc empties the search field. Ctrl+S is "Apply" on
a device's page.

Other pages of the system link a device below `/addons/logic/` as `#/devices/<interface>/<serial number>`, for
example `#/devices/HmIP-RF/00000000000006`; the address of one of its channels (`…/00000000000006:3`) opens the device.

When part of the system cannot be reached right now, Homematic IP for example, the page says so above the list. Its
devices stay in the list from the last reading, grey and with the state "Unknown", until it answers again.

The [expert view](#links-expert) (the button *Expert view* above the list and on a device's page) holds for the devices too: the list then shows the columns serial
number, interface and transmission mode (Secured or Standard) and the devices of other interfaces; a device's page
names its serial number, interface, transmission mode and the reception strength (RSSI) of the device and of the
system, and its settings show every parameter of the device and its channels - those the WebUI's forms do not offer
too - with its technical name, the allowed range and the default. Everything only the expert view shows carries the
mark "Expert". It checks every value before it is transmitted all the same.

### <a id="device-settings"></a>Set a device

A device's page shows its settings one below the other: under "Device" those of the device itself, below them each
channel ("Channel 1", "Channel 2" …) with its name. These are the WebUI's forms, with its words and choices; a
thermostat's week programme has an editor of its own. An actuator's week program (switch, dimmer and blind actuators)
is edited in the [output view](#outputs): here the page only says how many switching times it has, with "Edit the
week program" as the way there. Where a device has nothing to set, it says "No parameters to set".

What you change is not transmitted at once. The bar at the bottom names every change with its old and new value;
"Apply" (or Ctrl+S) transmits them all at once, "Discard" takes them back. Only the changed values are transmitted,
and each is checked first - a value outside the allowed range is not sent. The channels go out one after another with
the [pause between write commands](#pacing), so the radio is not overloaded; meanwhile the bar shows how far the
transmission is, and it waits while another change (a direct link, say) is being transmitted to the same interface.
Afterwards the bar says "Transmitted" or, when the device has not fetched the data yet, "Configuration data ready for
transmission"; an error names the channel whose values were not transmitted, and its changes stay.

"Set like channel 1" appears at a channel whose settings are exactly those of a channel before it, such as the second
button of a remote: it takes that channel's values (your changes not yet applied included) as changes of this one.

When configuration data waits for the device, the top of the page says so, and what to do for this kind of device
(the same notice as on the [direct links](#links-pending)). In the list the device's state says "waiting for device"
meanwhile, with what to do in its tooltip.

A blind or shutter actuator shows its running times under "Blind calibration". Where it has the automatic calibration
(the detection of the end positions is switched on and transmitted), "Start calibration" starts a calibration run: the
blind travels to both end positions, and the device measures the running times and stores them. The run can be
stopped at any time; afterwards the page reads the measured running times from the device.

### <a id="device-states"></a>State and filters

The state names the device's most important service message in the WebUI's words, such as "Device communication
disturbed", "Battery status low" or "Configuration data ready for transmission"; when a newer firmware is ready,
"Update available"; otherwise "OK". When a device has several messages, the tooltip shows them all.

The filters above the list count along:

- **All** - every device;
- **Inbox** - devices newly taught in that have no name yet;
- **Service messages** - devices with at least one service message;
- **Update available** - devices with a newer firmware ready for them.

### <a id="device-inbox"></a>Inbox

Devices newly taught in are in the inbox above the list until they have a name. Devices that were already taught in
when the addon was installed are never there, not even without a name; name those on their page. For each device in
the inbox, enter a name and choose its room and function. If you leave the name empty, the device keeps the WebUI's name of type description
and serial number.

The channels take over the device's name, room and function: a channel is then called like the device with its
number, such as "Hall light:3", and is in the same room and function. Under "Channels" you can turn that off or give a
channel a name, room or function of its own; "As the device" takes the device's value. A channel that already has a
name of its own keeps it.

"Test" checks the device before you name it: a switch or dimmer actuator is switched briefly and set back; the test
passes when the device reports the new state. For another device, such as a push-button or a window contact, the page
waits up to a minute for a message - operate it in that time. A blind actuator is not moved. The test is optional.

"Done" writes name, room and function to the system; the device leaves the inbox. "All done" does that for every
device in the inbox at once. The notice that confirms it offers "Undo" while the page is open.

### <a id="device-rooms"></a>Rooms and functions

The place **Rooms and functions** of the navigation holds the system's rooms and functions. A new room or function is made with a
name and "Add"; "Rename" changes the name in the page's language (in both, when it was the same in both); "Delete" asks
first and says how many devices the room is assigned to - that assignment goes, and what lies below it is deleted with
it. Every change can be undone in the notice above while the page is open.

You assign a room and a function to several devices at once in the list: tick the devices (the checkbox in the table's head
selects every device shown), choose the room and the function and "Assign". "Unchanged" keeps the assignment, "No
room" and "No function" remove it. With "Also the channels" the assignment applies to the devices' channels too, as
the WebUI knows it. The notice undoes this as well.

### <a id="device-teach-in"></a>Teach-in devices

"Teach-in devices" above the list (on a phone the round button at the bottom right) opens the teach-in dialog. Like
the WebUI it has a section per radio type - Homematic IP, Homematic and, when the system has a wired interface,
Homematic Wired. Each section starts its teach-in mode on its own: "Teach-in HmIP device" or "Teach-in HM device"
starts it for 60 seconds, and the time runs down beside it; "Extend" starts it anew, "End" ends the mode. Within that
time activate the teach-in mode of the device - usually with its system button or by inserting its batteries; the
device's manual says how. Closing the dialog ends every teach-in mode it started.

**Homematic IP with a code.** When the system has no internet access, or does not find a device's key by itself,
enter the code from the device's sticker: SGTIN and KEY as printed, and "Add". Pasting the whole text of the QR code
into either field works as well. Several devices one after the other are possible; the teach-in mode then admits
exactly those devices. Each code says what became of it: "Code recorded - waiting for the device", "Taught in", or
why the device was not taught in - because the KEY does not match it, for instance; the reason is the system's own
explanation. A device turned down without a code is named with the reason too, instead of nothing happening. When
the system teaches Homematic IP devices in without the key server (local key mode), the dialog says so: a device whose
key the system does not have yet then needs its code.

**Scan the code.** Quicker than typing: "Take a photo of the code" opens the phone's camera (or the picture picker),
and the dialog reads the QR code from the photo and adds it to the list. That always works, also when you open the
system over HTTP. Over HTTPS there is "Scan the code" as well: the camera stays open and you hold one sticker after
another in front of it; each new code joins the list, and the phone vibrates briefly. Over HTTP the dialog offers the
link "Open the HTTPS address for the live scanner" for it. A QR code that is not a Homematic IP code is not taken.

**Homematic.** When a device still belongs to another security key, from an earlier central unit for instance, the
dialog asks for that key with the WebUI's "confirmation prompt"; "Set security key and try again" starts the teach-in
with it once more. In the [expert view](#links-expert), "Teach-in device with serial number" teaches a device in by
its serial number - not every device can do that.

**Homematic Wired.** Many wired devices announce themselves when you activate their teach-in mode. "Search HM Wired
devices" finds the others.

The devices taught in appear in the dialog under "Found", with the same fields as in the [inbox](#device-inbox):
name, room, function, "Test" and "Done". Devices you do not name there stay in the inbox.

The dialog has an address of its own, `#/devices/teach-in`: a bookmark opens it directly.

### <a id="device-delete"></a>Deleting a device

"⋯" beside the name on a device's page opens its actions; "Delete" opens "Delete and reset device". Before the click
the dialog names what goes with the device: the direct links it is used in, and what of Logic names it - the
[programs that use it](#program-list-device) (they have to be adapted afterwards), the system variables that name it
or are [assigned to one of its channels](#var-channel), and the [device helpers](#helpers) that use it. Each of them
is a link. Then it offers the WebUI's delete options:

- **Restore the factory settings of the device** (preselected): the device is deleted from the system and its factory
  settings are restored; it can be taught in again afterwards, also to another central unit.
- **Teach-out device** (Homematic and Homematic Wired only): the device is deleted from the system; it keeps its
  settings, and direct links stay in the other devices.

When the device cannot be reached at the moment ("Device communication disturbed"), the dialog offers the two ways out
at once, for which the WebUI needs a failed attempt first: **Delete automatically later** deletes the device as soon
as it can be reached again - until then the device's page says so, and "Cancel deleting" takes it back; **Delete
from Homematic CCU** deletes it from the system at once without resetting it (for a broken or lost device). When the
system refuses the delete, the dialog offers the same ways out, and "Repeat". In the expert view the dialog shows the
call it sends, such as `deleteDevice("…", 1)`.

The device's names, rooms and functions leave the system with it; taught in again, it starts in the inbox. Deleting
cannot be undone. Heating groups are deleted under [Groups](#device-groups).

### <a id="device-exchange"></a>Exchanging a device

When a new Homematic device replaces an old one of the same type that can no longer be reached (a broken one, say),
teach the new one in and choose "⋯" → "Exchange" on its page. The dialog shows the devices whose place it can take;
after "Exchange" the new device takes over the old one's settings and direct links, the system moves the names, rooms
and functions, and the old device is deleted. Homematic IP has no device exchange, as in the WebUI. The exchange
cannot be undone either. The new device has its own address: programs and variables that name the old one are moved
to it with [Replace a device](#replace-device).

### <a id="device-groups"></a>Groups

The place **Groups** of the navigation holds the system's heating groups, as the WebUI's "Groups" page has them: a heating control
of Homematic thermostats ("Heating control") or of Homematic IP ones ("HmIP heating control"), whose devices then
work as one. "New group" asks for the group's name and type and the devices it holds - "Devices that can be added"
are the thermostats of that type that are in no group yet; "Edit" changes the name and the devices (the type stays).
The system then transfers the new configuration to the devices; a battery device takes it when it wakes up.
"Delete" asks first; the group's virtual device goes with it, and its devices are controlled on their own again.

Each group is a virtual device (`INT000000…`) in the device list; its name is the group's name with that address,
until you give it another. Its settings are the device's settings page - among them the group's week programme, which
the thermostats of the group follow (see [Set a device](#device-settings)).

### <a id="device-firmware"></a>Device firmware

The tab **Firmware** of the place *Devices* lists the firmware of every device - Homematic, Homematic IP and Homematic Wired - with the version the
system offers and its state in plain words. The groups have no firmware and are not listed.

**Where the files come from.** The system downloads new device firmware from eQ-3 itself, once a day when you have
switched it on. That, and delivering a downloaded file to the devices, is done on the system page "Updates"; this page
links to it. A device whose newer version eQ-3 lists but the system does not offer yet says *Newer at eQ-3*.

**Updating.** Select the devices and choose *Update selected*, or *Update* in a device's row. The system updates them
one after another, never two at once; while the radio is busy (an interface's duty cycle at 80 % or more) it waits
and goes on by itself, so the next update does not take the airtime the other devices need. The updates continue when
you close the page. *Empty the queue* takes the devices that wait for their turn out; an update that runs cannot be
stopped. An update is not undone.

The states:

| State | Meaning |
| --- | --- |
| Up to date | The device has the newest firmware the system knows. |
| Update available | The system offers a newer version; *Update* transfers and installs it. A Homematic battery device starts when you press its configuration button. |
| Waits for the transfer, Being transferred | Homematic IP: the system sends the file to the device in the background, one device after the other, with the percent and the time left where it knows them. For a battery device this can take 8 to 42 hours. |
| Transfer paused, Transfer interrupted | The radio was busy or the device could not be reached; the system continues by itself. |
| Ready to install | The file is on the device; *Update* installs it. |
| Waits for the device | The device installs when it wakes up; a battery device sooner when you press its system button. |
| Being installed | The device installs the new firmware. |
| Newer at eQ-3 | Deliver the file on the system page "Updates". |
| Not updatable over the air | The device cannot get new firmware by radio. |
| Updates itself | An access point that installs its firmware by itself in the background. |

## <a id="links"></a>Direct links

A **direct link** connects two devices directly: a key and a light, a window contact and a shutter, a motion
detector and a plug. It works without the system - the devices talk to each other, even while the system restarts.
The links are kept in the devices themselves; after a switch from a CCU they are therefore already there.

The **Direct links** tab beside the programs shows all of them; **New link** makes one, a click on a line opens it to
change, test and delete it ([Making and changing a link](#links-editor)), and **Changes** shows who changed which
link through Logic, and when ([Changes](#links-journal)).

- **A table, one row per link**, with the columns **Sender**, **Receiver**, **What happens** (the profile in the
  words of the CCU's interface, for example "Switch - on / off" or "Staircase light, 3 min"), **Ch.** (A, B or C where
  the receiver is a virtual channel of an output, with its role; see [Outputs](#outputs)), **Notes** and **Output**.
  A click on a column's label sorts by it; the filter button above the table opens a filter field per column (the
  sender's and the receiver's fields find rooms too). The **search** finds names, rooms, addresses and profiles.
- **Grouped** on request by sender, by receiver or by room: each group is a heading row with its links below it,
  and folds with **−**. Not grouped, the links are sorted by sender, then receiver. Search and grouping are in the
  page's address, a reload keeps them.
- **Notes** on a row, each with its meaning as a tooltip (and once more under *What the notes mean* below the table):
  - **also: 1 program** - a Logic program switches the same channel. Often that is meant (a program switches off at
    night what a key switched on); it is worth knowing all the same. A click leads to the program.
  - **waiting for device** - a device has not taken its configuration yet; the tooltip names it and says what to do
    ([Configuration data waiting for a device](#links-pending)). Once it has, the note says **transmitted**, in the
    same place and width.
  - **Expert** - the values match no profile ("own setting"); the link does what its values say.
  - **not readable** - the link could not be read from the device.
- **Output** leads to the view of the receiver's output ("what drives this output?").
- On a **phone** every link is a card of two lines: sender → receiver with its notes, then the channel and what
  happens. Grouped, the groups' links follow one another there.
- **Internal links** - a device's own keys to its output - and links from the central unit's virtual keys are
  hidden; the [expert view](#links-expert) shows them.
- **Reload** reads the links of every interface again. Otherwise the addon reads them at its start and whenever an
  interface reports that a device's links changed.

A click on a row opens the link. At the top stand **sender** and **receiver** side by side (in the
[expert view](#links-expert) with address, device type and channel type), below them the **profile** with its values
as the device management shows them. On a wide window a second column beside it shows what else acts on the
receiver: the programs that switch the same channel, and where the receiver is a virtual channel, **This output**
with its channels A, B and C and what feeds each of them (this link in bold), the result and *Open the output view*;
below that the link's *Changes made through Logic*. Every value of the link is shown by the
[expert view](#links-expert), whose button stands at the top right of the page. On a narrow window all of this
follows under the form.

The device page of the device management jumps straight into a device's links with the address
`#/links?device=<interface>/<address>`; its internal ones are listed there too.

On a program's page, an activity whose channel is also switched by a direct link says "Also controlled by a direct
link" with the links.

### <a id="links-editor"></a>Making and changing a link

**New link** leads to a link in three steps:

1. Choose the **sender** - the search finds devices, rooms and types. Only channels that can be the sender of a link
   at all are offered.
2. Tick the **receivers** - one or several. Only channels that fit the sender and are not linked with it yet are
   offered; where the receiver is a virtual channel, A, B or C stands beside it with its role. Several receivers must
   be of the same type as the first (one key on three equal switch actuators); a receiver of another type gets a link
   of its own.

Both are a table with the columns **Name**, **Address**, **Device type** and **Channel type**: each column sorts by a
click on its label and has a filter field of its own (*Name* finds the device's name and the rooms too); a ticked
row is marked. On a phone the table becomes a list under the search. The central unit's virtual keys are offered in
the [expert view](#links-expert) only.

**Several senders with several receivers:** a click on a sender's name chooses it alone; ticking it (or *add senders*)
lets more senders join - only of the same kind as the first (the same device type, firmware and channel type, so a
value means the same on each), and the same holds for the receivers. Every sender is then linked with every
receiver, one link after the other, each checked and set up on its own: a link that fails is undone alone and the
others stay, a sender that is asleep makes its links wait. The result names every link; **Remove these links again**
removes the whole set, and **Undo** makes it again.

3. **What should happen?** - choose a **profile** (*Switch - on / off*, *Staircase light* …) and set its values as the
   device management does. The profiles and their words are those of the CCU's interface. Where a pair has no
   profile, the expert view sets the values.

**Name** and **description** are proposed ("sender with receiver", with their names) and can be changed. **Apply** makes the links,
one after the other, and says per receiver what became of it:

- **set up** - the link is in the device; where the device reads a value back other than it was written, its name
  is shown.
- **waits for device** - a battery-powered device is asleep. The link is made; the rest is sent when the device has
  taken it - press a key on the device or wait until it wakes up. Until then the list marks it, and a notice under
  the result names each device that waits ([Configuration data waiting for a device](#links-pending)).
- **failed** - nothing was kept. When a step goes wrong, Logic undoes everything it had already done for this
  request; **a half set-up link never stays behind**. Whatever could not be undone is named in the message.

An **existing link** is changed on its page: another profile, other values, name and description. Until **Apply**
the devices keep their values; **Discard** resets the page. Only what changed is written.

**Test: short** and **Test: long** make the receiver act as on a short or long press of the sender, with the stored
values - without anyone walking to the key. Where the sender is a virtual key of the central unit, the key is pressed;
then every receiver linked with it acts.

**Delete** asks first and deletes the link in both devices. Afterwards **Undo** stands above the list: it makes the
link again with its name and all its values, while the page is open.

Logic checks every value against the device's description before writing it (type, range, allowed values); a value
the device does not know never leaves the system. Where a link was changed meanwhile - in another browser, in the
device management - the page says so, reads it again and has the change checked once more instead of overwriting the
other one.

Making, changing and deleting links needs a session at the level *configure* or above; at *operate* they can only be
seen. A user at *configure* or *operate* finds Logic's page with the tab *Direct links* alone: the programs, the system
variables, the settings, the assistant and the import stay with the level *administer*. Where a link's receiver is also
switched by a program, such a user sees the program's name, without a way to it.

### <a id="links-expert"></a>Expert view

The button **Expert view** stands on every page it changes - the list of links, a link, a new link, an output, the
device list and a device's page - and switches it for all of them at once. It shows what is in the way day to day:

- a device's **internal links** (its own keys to its output),
- the **central unit's virtual keys** as senders,
- addresses and channel types, the channel numbers of A, B and C,
- on a link's page **every value** of receiver and sender, also those no profile knows, and the profile **Own setting
  (expert)**.

It holds for the [devices](#devices) too. It changes what is shown, never what is checked. The choice is kept with the
user account and so follows it to every browser; a session without a user account (an API token, say) keeps it in this
browser. While it is on, the button is marked.

The profile's fields and the expert view's values are two views of the same link: a value changed in the profile shows
among *Receiver: every value* at once, and a value changed there shows in the profile's fields where the profile has
it. What is changed and not applied yet is marked in both. A value the profile cannot have makes the link an **own
setting**; the page says so, and nothing is put back - choosing a profile sets that profile's values again. *Apply*
writes the one state both views show.

### <a id="links-journal"></a>Changes

**Changes** in the Direct links tab lists every change made to a link through Logic, the newest first: when, who,
what (created, changed, deleted, rule changed, taken by the device, given up) and what it was before and after - as a
sentence ("Switch - on / off → Staircase light, 3 min") or with the values that changed. A link's page shows its own
entries.

Changes made elsewhere - in a CCU's WebUI, in another program - are not in it; the devices keep the links themselves.
The last 500 entries are kept.

### <a id="links-pending"></a>Configuration data waiting for a device

A device takes what Logic writes for a link - the link itself, its values, a rule - when it is reached. A
battery device that sleeps takes it later; until then the system marks it with *configuration data ready for
transmission*. Logic shows that wherever it writes:

- on a **link's page**, for its sender and its receiver;
- in the **output view**, for the actuator and the senders linked to it;
- under the **result** of a new link;
- in the **list**, as the mark *waiting for device*; its tooltip says the same as the notice.

The notice names each device that waits and says what to do, by the kind of device:

- **mains-powered and wired devices** take the data by themselves within a few seconds; if the notice stays, check
  the power supply, the radio range or the bus;
- **devices the system wakes by radio** and **thermostats and weather sensors** take it by themselves, usually within
  a few minutes; pressing the device's system or teach-in button is faster;
- **battery remotes and wall switches**: press a key on the device;
- **battery sensors** (contacts, motion detectors): trigger them once;
- **devices that only listen while set to configuration**: press their teach-in button.

The state is asked of the system every few seconds while the notice is shown: once the device has taken the data,
the notice says *configuration data transmitted* in the same place, until the page is left.

### <a id="outputs"></a>Outputs and virtual channels: what drives this output?

Homematic IP actuators have **three virtual channels** per output, A, B and C. Links, programs and the device's
week program write into these three channels; the output itself combines their levels by one **rule** per channel,
in this order: `((0 rule_A A) rule_B B) rule_C C`. What reaches the output is reported by the channel before them
(the *transmitter* channel) - a few seconds later.

The view of an output shows for each channel:

- the **level** the system heard last,
- the **rule** in the words of the CCU's interface (OR, AND, AND_INVERS …; on blinds also the slats' rule),
- what **feeds** it: links with their sentence, the device's own keys, week program entries whose target mask hits
  this channel, and Logic programs that switch it,
- a **role**, where the setup suggests one:

| Role | Setup |
| --- | --- |
| Normal | channel A, the usual target of keys, the week program and programs |
| Minimum position | B or C with OR, fed by a contact, a handle or a wind or rain guard (shutter, blind) |
| Base level | B or C with OR, fed by the week program, a threshold or a program (light, switch) |
| Cap | B or C with AND, fed by the week program or a fixed level |
| Enable | B with AND, fed by an on/off sender |
| Block | B or C with AND_INVERS |
| Range | B or C with MULTI and a fixed level |
| Keys first | C with OR, fed by the device's keys |
| Program override | B or C with OR, fed only by a Logic program |

A role is a hint, not a setting; without a matching setup none is shown.

Below are the **result** - the formula with the rules and, where every level is known, what it gives - and the
**action when the device gets power** for each channel. That action is a setting in the device and is changed in the
device management.

Above the table the **chain** shows the same formula left to right: 0, then each channel with its rule and level,
then the output.

**Changing a rule** (sessions at *configure* and above): *Rule…* on a channel opens its rule with the choices the
CCU's interface offers for the device (switch actuators 7, dimmers and blinds all 17; blinds and coloured lights a
second rule). Before anything is written, a **truth table** shows the output for every on/off state of A, B and C,
with the rule now and afterwards; the rows that change are marked. On A, a rule like AND makes A useless: the device
starts from 0, and 0 AND A stays 0 - the page warns. *Apply* writes only a value the device lists for the rule. A
changed rule takes effect **at the next level change** of one of the three channels (measured on the devices); the
same level sent again is not such a change, so the output may show the old result until then. *Undo* puts the rule
back.

**Setting a level** (sessions at *operate* and above): *Level…* sets a channel on or off, or to a percentage, as a key
press or a program would - the rescue for a B or C left on. Its links and programs set it again at their next change.
The output reports its new state a few seconds later.

**The device's own keys on C** (expert view, *configure*): a device with keys of its own (a dimmer with its button)
links them to A. *Move the device's keys to C…* moves those internal links to C in one step, with the same values;
the keys then act through C and its rule, links and programs keep A. *Undo* moves them back.

**Linking to B or C**: when a new link goes to B or C, the link editor says which rule that channel has and asks
whether it fits; *Check the rule* opens it here.

**A program that reads A, B or C** reads an input, not the output. Its page says so under the condition and names
the channel that reports the output.

### <a id="bridges"></a>Bridges between interfaces

A key on one interface cannot be linked directly to an actuator on another: an HmIP wall button and a BidCos-Wired
dimmer, a BidCos-RF remote and an HmIP blind actuator. A **bridge** closes the gap. Logic links two of the **virtual
keys** of the actuator's interface (each interface has 50) to the actuator, one for *up* (on, brighter, open) and one
for *down* (off, darker, close), and presses them while the real key is pressed: a short press switches, a held key
dims or moves step by step, at most one step every 300 ms - surplus presses are dropped, never queued, so the light
stops when the key is let go.

*Direct links → Bridges → New bridge*:

- **Actuator**: a dimmer or a blind actuator of any interface.
- **Mode**: *two keys* - one sender switches on and dims up, another switches off and dims down; or *one key* - a short
  press switches on and off, a held key dims up and down in turns (at the ends the actuator's level decides).
- **Senders**: keys on *another* interface than the actuator (on the same one, link them directly). Without a sender
  the virtual keys are pressed from outside - by a program, another system or a script.
- **Step per press** (dimmers): 5 % unless you set another.

Logic picks two free keys from 50 downwards (no link, no name, no other marker), shows what it will do, and after
*Apply* names them after the actuator (*Flurlicht ▲*, *Flurlicht ▼*) and marks them as the bridge's. The bridge is a
file of Logic's tree (`bridges/<id>.yaml`, with versions like the programs); its links are named `logic-bridge:<id>`.
An HmIP sender is told to the system as used, so its presses arrive. A bridge opened shows its state (*active*,
*waits for the device*, *changed elsewhere*, *a link is missing*), its keys, *Test* buttons for both keys and
*Write again* for links changed elsewhere; *Remove* removes both links and frees the keys. Changing bridges needs the
level *configure*, as the direct links do.

**From ccu-addon-longpressdim:** Logic took over this addon's function. *Import from longpressdim* reads its bindings
(longpressdim must still run for this) and takes each over **inactive**: the links stay as they are and are only
renamed. Remove longpressdim on the system's Addons page - its links and names stay - and then *Activate* each bridge.
Logic refuses to activate while longpressdim still answers: two relays would double every step.

## <a id="time"></a>Time modules
A time module is a condition line that depends on the clock: *daily at 06:30*, *at the weekend from 20:00 to 10:00*,
*every 15 minutes*, *from sunset to sunrise*. Time modules come in with the import from the CCU and behave here as
there - where the CCU was measured it is the reference; what is deliberately different is under
[The clock change](#time-dst) and in the table [What differs](#differences).

Like every line a time module has a trigger mode, **trigger at the times** or **check only** - but for a time module
the mode changes nothing: **a time module always triggers.** The program is evaluated at each of the module's times
(a point, a range's begin and end, every firing of an interval), also when the line says *check only*. That is how the
CCU behaves, whatever its manual says, and programs imported from one have grown used to it; the page marks every time
module line with ⚡, and the import report names the programs it concerns. To use a time of day as a mere condition
without the program running at its begin and end, set a system variable from a small program of its own and check
that variable.

### <a id="time-kinds"></a>Point, range, interval
| Time module | Fires | Is true |
| --- | --- | --- |
| **Point in time** (*at 06:30*) | once, at its instant: the program evaluates and runs "Then" | at its instant only (that second). When another trigger evaluates the program at another time, the line is false |
| **Range** (*from 22:00 to 06:00*, *all day*, every astro time) | at its begin (true: "Then") **and at its end** (false: "Else") | from its begin to its end; the begin belongs to it, the end does not |
| **Interval all day** (*every 15 minutes*) | at every multiple of the interval after midnight; at midnight the count begins again, so the last interval of a day is shorter when the interval does not divide the day | all day: when another trigger evaluates the program between two firings, the line is true. Only until its first firing after a start of the addon it is false (as on the CCU) |
| **Interval in a range** (*every 5 minutes from 22:27 to 23:42*) | at the begin and then at every interval from the begin ("Then"), once more at the end ("Else") | inside the range |
| **Interval at a point** | once a day, at the point - an interval needs a range | at its instant only |

- When two time modules of one program fire at the same instant, the program is evaluated **once** (the CCU ran it
  twice). A program with several time modules gets each one's begin and end: with an "Else", that runs at every end at
  which no other condition is true.
- A program that has only points in time as triggers is false at any other time: evaluated by hand or at system start,
  its "Else" runs.
- For a range over midnight the weekday and the date are those **of the day it begins on**: *at the weekend from 20:00
  to 10:00* ends on Monday at 10:00.
- *All day* on consecutive days fires its begin at every midnight; there is an end only when the next day does not
  belong to it any more.

### <a id="time-pattern"></a>Patterns
| Pattern | Meaning |
| --- | --- |
| once | on one date |
| daily | every day, every *n* days, *on workdays* (Monday to Friday) or *at the weekend* |
| weekly | on the chosen weekdays, every week or every *n* weeks (a week runs from Monday to Sunday) |
| monthly | on the *n*-th day or on the first … fifth of a weekday, every month or every *n* months |
| yearly | on the *n*-th day of a month or on the first … fifth of a weekday in a month |
| interval | see above |

- **Every *n* days, weeks, months** counts from the begin of the validity: from its day, its week, its month. (The
  CCU computed "every *n* months" wrongly in several cases; here it is right.)
- **A day the month does not have** does not happen: the 31st does not fire in April, 29 February only in a leap year,
  a fifth Friday only in months with five Fridays. Nothing is moved to another day.

### <a id="time-validity"></a>Validity
- **Begin:** what begins at or after this moment counts. A date without a time is the start of that day.
- **Ends on:** a date without a time includes that day, as on the CCU: *ends on 10 November* still fires on the
  10th and no more on the 11th. With a time (in the file only), what would begin at or after that moment does not
  happen any more. A range that began before it still ends.
- **Ends after *n* times:** counted on the calendar from the begin of the validity, not with a counter - after a
  restart it is the same last time. For an interval every firing counts.

### <a id="time-dst"></a>The clock change
Time modules go by the clock of the system in its time zone.

- **A time the day does not have** (in spring the hour from 02:00 to 03:00): it happens at the moment the clock
  jumps - *02:00* and *02:30* both fire at 03:00. Nothing is left out. (An old CCU fired such a time an hour early, at
  01:00 and 01:30 winter time; here it is the jump, as on a current one.) A range that lies inside the missing hour
  altogether (*02:10 to 02:30*) begins at the jump and ends a second later, so its "Then" and its "Else" both run.
- **A time the day has twice** (in autumn the hour from 02:00 to 03:00): it happens the first time, and only then.
- **An interval keeps its spacing**, as on the CCU: *every 7 minutes* fires at 01:59 and next at 03:06 in the spring
  night, at 02:55 summer time and next at 02:02 winter time in the autumn night - seven minutes apart each time. All
  day it counts from the day's first moment, so on these two days its times are not the usual ones on the clock
  after the change (*every 2 hours* fires at 03:00, 05:00 … in the spring night); at midnight it begins again.
- **A range ends at its clock time:** *22:00 to 06:00* ends at 06:00, also in the night of the change - it then lasts
  seven or nine hours.
- **A delay is a duration** and stays one: *delayed by 2 hours* is two hours in that night too.

### <a id="time-astro"></a>Astro: sunrise and sunset
An astro time module is always a range: *during the day* from sunrise to sunset, *at night* from sunset to the next
sunrise; the begin can be shifted by minutes either way, and instead of lasting to the sun's other event the range can
have a fixed length (*from 30 minutes before sunset, for an hour*). The times are computed for the
[location](#time-location) and are the real sunrise and sunset, to about a minute. **The CCU's own times are not**: its
sunrise and sunset are off by up to about ten minutes, mostly in autumn (on 10 October at 48.8° N, 9.2° E the CCU has
07:44 and 18:38, the sun rises at 07:36 and sets at 18:46). An imported astro program therefore runs some minutes
earlier or later here than it did on the CCU; what it does, and in which order, is the same. Beyond the polar circles, on days without
a sunrise or a sunset, the time module does not begin; *during the day* stays true throughout the midnight sun, *at
night* throughout the polar night.

### <a id="time-location"></a>The location
For sunrise and sunset the addon must know where the system stands: latitude and longitude in degrees, north and east
positive (Berlin: 52.52 and 13.405). The **Settings** tab holds it; an import takes the CCU's location when none is
set yet. **Without a location an astro time module never triggers** - the program then carries the mark *no location*.

#### <a id="time-location-map"></a>The browser's location and the map
The two numbers need not be typed:

- **Use the browser's location** asks the browser where it is and enters that into the fields. The browser asks for
  permission first. It gives its location only to a page opened over **HTTPS**; when the page is open over HTTP it
  says so and, where it can, offers the link to the same page over HTTPS. Inside the system's page the location
  cannot be asked (the system does not allow it to the pages it embeds): the page then offers to open Logic in a tab
  of its own. When the permission is refused, the browser does not answer in time or cannot find out where it is, the
  page says which of these it was.
- **Set on a map** unfolds a map: a click sets the point, the marker can be dragged, and the fields and the marker
  follow each other. Without a location the map shows Germany, Austria and Switzerland, with one the place.

Either way the location is kept only with **Save**. The fields hold five decimals, about a metre.

**The map loads map tiles from `tile.openstreetmap.org`**, the tile server of
[OpenStreetMap](https://www.openstreetmap.org/copyright): the browser fetches them there once the map is unfolded,
and not before. The server sees the address the browser comes from, the part of the map shown and the address the
page is open at (without its path). The addon itself fetches nothing, and who does not unfold the map contacts
nobody. Without a connection to the internet the map stays grey; the fields and the browser's location work without
it. The map itself ([Leaflet](https://leafletjs.com), BSD-2-Clause) is part of the page and is loaded from nowhere
else.

### <a id="time-clock"></a>The clock of the system
- **After the start** the addon waits until the clock of the system is set (a system without a clock battery starts
  with an old time until the network is up): until then no time module fires and none is true, and the program carries
  the mark *clock not set*. If the clock stays unset for five minutes, it runs on the time there is.
- **Nothing is made up:** what was due while the addon was not running does not happen. A range that is under way is
  simply true after the start.
- **When the clock is set forward**, what was passed over by at most two minutes runs at once - for its own instant.
  What lies further back is not made up; the program's history notes it.
- **When the clock is set back**, a step of up to two minutes fires nothing twice. A larger step means the time was
  wrong before: the schedule follows the new time.

### <a id="time-next"></a>The next time
The program list shows when a time module next triggers the program; inside the program every time module line has
its next five times below it (for ranges with *begin* and *end*), when it last fired and whether it is true right now.
The times are those of the system's clock, not the browser's. An inactive program shows the next times of its time
modules too - it is triggered again only once it is active, and nothing is made up then.

### <a id="time-fields"></a>Time modules in the file
| Field | Meaning |
| --- | --- |
| `kind` | `once`, `interval`, `daily`, `weekly`, `monthly`, `yearly` |
| `at`, `all_day`, `astro` | exactly one: the clock time `"HH:MM"` or `"HH:MM:SS"`; `all_day: true`; `astro:` `day`, `night`, `before_sunrise`, `before_sunset` (and `sunrise`, `sunset`, as old CCUs stored *during the day* and *at night*) |
| `offset` | the shift of an astro begin, e.g. `30min` |
| `point` | `point: true` makes an astro module a point instead of a range: it triggers once, at the sun's event shifted by `offset` (the CCU has ranges only) |
| `twilight` | `civil`, `nautical` or `astronomical`: sunrise and sunset become the dawn and the dusk of that twilight (the sun 6, 12 or 18 degrees below the horizon) |
| `duration` | makes a clock time a range, and gives an astro range a fixed length (at most seven days) |
| `interval` | the interval of an `interval` module |
| `every` | every *n* days, weeks or months, counted from `from` |
| `weekdays` | `mon` … `sun`: the days of a weekly module, *workdays*/*the weekend* of a daily one, with `nth` the one weekday of a monthly or yearly one |
| `day`, `nth`, `month` | the day of the month, or the `nth` (1 to 5) weekday; `month` is a yearly module's month |
| `date` | the date of a once module, `"YYYY-MM-DD"` |
| `from`, `until`, `count` | the validity: `"YYYY-MM-DD"` or `"YYYY-MM-DD HH:MM"`; `count` needs `from` |

## <a id="schedule"></a>Schedule
The **Schedule** tab shows what is armed: every time module of every program, and every delayed activity that is not
due yet - what fires next comes first.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/07-schedule-dark.png"><img alt="The schedule" src="../screenshots/en/07-schedule.png"></picture>

- **Time modules:** the module in words, its program (a click opens it), **when it fires next** - with *begin*, *end*
  or *repeat* for a range - how far away that is, and when it last fired since the addon started. A range that is
  under way is marked *true now*. The bar below the distance shows how much of the way from the last firing to the next
  is gone.
- A time module that does not fire says why instead of a time: the program is inactive or faulty, the clock of the
  system is not set yet, or sunrise and sunset have no location (see [The location](#time-location)).
- **Times are the wall clock of the system**, not of the browser. A time on the other side of a clock change carries
  its offset (*UTC+2* while the clock still shows winter time): *02:30* on the night the clock goes forward is listed
  at *03:00 UTC+2*, the moment it happens (see [The clock change](#time-dst)).
- **Counting lines:** a condition line with *for at least …* (see [Beyond the CCU](#additions)) is listed while its
  comparison holds - marked *counting*, with the moment it will have held long enough and the bar for how much of that
  time is gone. Once it is reached the line is *true now* until the comparison ends; then it leaves the list. A line of
  an inactive program counts as well.
- The filter shows everything, the time modules only, the pending delays only or the counting lines only; the search
  looks at what, the program and the target.

### <a id="schedule-delays"></a>Pending delays
A delayed activity is listed from the moment its block ran until it is due: *delay of 30 s*, the program and the target
it writes or runs, when it is due and how far away that is. Two buttons:

- **▶ Carry it out now** does the activity at once instead of when it is due - once; it is gone from the list.
- **✕ Cancel** removes it: it will not happen. That is what the block's *end running delays* does for its targets
  (see [Activities and delays](#delays)), here for one activity by hand.

A delay survives a restart of the addon and of the system; one that came due while the addon was not running is
dropped, not made up (see [What differs from the CCU](#differences)). After a power cut, a delay set in the last 15
seconds and one shorter than a minute are not there ([Writing to storage](#storage)).

## <a id="settings"></a>Settings
The **Settings** tab holds the [location](#time-location), the pause between write commands, the loop guard, how often
the addon [writes to storage](#storage) and the webhooks' [secrets](#secrets), and shows the time the addon goes by. The settings are in the file `settings.yaml` beside the programs and variables and
are part of the history; what is not set there has its default.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/18-settings-dark.png"><img alt="The settings" src="../screenshots/en/18-settings.png"></picture>

### <a id="pacing"></a>Write commands
Programs send their write commands to radio devices (HmIP-RF, BidCos-RF) one after the other, each waiting for the
answer of the one before, with a **pause between two** - 300 milliseconds unless set otherwise (100 to 10000;
`pacing_ms` in the file). A program that switches twenty shutters, or the start of the system, therefore does not
become a burst on the radio that uses up the duty cycle. Wired and virtual devices are not paced. A command the system
refuses is counted on the program and not repeated.

The same pause holds for everything the addon writes to devices: the steps of a direct link, a device's settings and
its function test. Such changes take their turns one after the other per interface; the programs' commands do not wait
for one to end, but they keep the pause to its commands.

### <a id="loop-guard"></a>Loop guard
A program that writes what it triggers on would run forever. A program that runs **more than 20 times within 10
seconds** is therefore **paused for 60 seconds**: it is marked *paused* in the list, its runs say so, and after the
pause it runs again. The three figures can be changed (2 to 1000 runs, 1 to 600 seconds, a pause of 1 to 86400
seconds; `loop_guard` with `runs`, `window_seconds`, `pause_seconds` in the file). A program that is paused again and
again has a fault in its logic - the pause only keeps it from flooding the system.

### <a id="storage"></a>Writing to storage
Most systems keep their data on a memory card, and a card wears with every write - however small it is: the file
system adds its own bookkeeping to each one. The addon therefore writes seldom, and quickly only what must not be lost:

| What | On storage | A power cut costs |
| --- | --- | --- |
| A [delay](#schedule-delays) of a minute or more that was set, cancelled or carried out | within 15 seconds | one set or changed in the last 15 seconds |
| A delay shorter than a minute | not while the addon runs - at a stop | the delay: after a power cut it would be past due anyway (a start of the system takes about a minute), and one that came due while the system was off is not made up |
| What you enter on the page; an [alarm](#alarms) that is triggered or acknowledged; an edit, an import | within 5 seconds - within half a minute when one follows the other | the last seconds |
| A value a program or other software changed; a program that ran; what a line with *trigger when changed* last saw; a change of a [logged](#variable-page) variable; the day's turn of a [device helper](#helpers) | within 20 seconds; when such changes keep coming, at the **pace of changes**: every 15 minutes unless set otherwise (1 minute to 1 day, never longer than the interval; `changes_minutes` in the file) | at most that pace: 15 minutes |
| What comes back by itself: the counting of the device helpers, [computed values](#computed), the time of a write that changed no value | at the **interval**: every 6 hours unless set otherwise (1 minute to 1 day; `save_minutes` in the file) | nothing that stays lost - see below |
| The entries of the [History](#trace) | every 15 minutes, only the new ones, compressed | at most the last 15 minutes of the History - nothing else |

- **A stop loses nothing.** When the addon or the system is stopped, restarted or updated, everything is written first.
- **A daemon that hangs is restarted.** The addon tells the system every half minute that it is alive - only after its
  programs' engine has answered. When that stops for a minute, the system restarts the addon (from openccu-lite
  2.1.0-dev.0 on); what was last on storage, as in the table, is where it goes on.
- **A device helper after a power cut:** its amounts and the device's reading they were counted up to are stored
  together, as they stood at one moment. The device goes on counting meanwhile, and its first report after the start is
  counted from the stored reading - the total and *today* are whole again. The day's turn is written when it happens,
  so *yesterday* stays right. Only what a device counted before it restarted itself, or before its counter began anew,
  in exactly that time is missing.
- **A computed value** is calculated anew as soon as its inputs report.
- **The History** is kept in memory and goes to storage every 15 minutes and at every stop; each entry is written
  once. After a power cut it ends at most 15 minutes before the cut; the programs, the variables' values and the
  delays are not affected by that.
- **A value a program changed** in the last minutes before a power cut can be the older one afterwards - at most as
  many minutes as *Changed values at the latest after* says, and only when programs change values all the time: a
  change after a quiet time is written within 20 seconds whatever is set. Programs with
  [check at system start](#start) are evaluated again then, as on the CCU. A shorter pace is more writes for a system
  whose values never rest (at a minute about as many as before this setting existed), a longer one fewer.
- Whenever something is written, everything that differs at that moment goes along: the counters too, as they stand.
- Only what changed is written. The changes are appended, compressed, to a small file (`state/state.json.delta` in
  the addon's data folder) beside the whole state (`state/state.json`, with the one before it as `state.json.1`); the
  whole state is written at a stop and when the changes have grown large. The delays work the same way: the ones that
  came or went are appended to `state/pending.json.delta` beside the whole list (`state/pending.json`). The History is
  in `state/trace.0.gz` and `state/trace.1.gz`, used in turn. A line or an entry that a power cut ended in the middle
  is recognised and left out; everything before it counts. A backup of the system takes these files as they are.
- With an interval of a few minutes the addon writes about as often as it would without this setting: on a memory card
  leave it at hours. The line under the setting says how often the addon has written since its start.

### <a id="secrets"></a>Secrets
A token or a password a [webhook](#webhook) or a [command](#command) needs is not written into the program: it is
entered once under **Secrets** with a **name** (lower-case letters, digits, hyphens), and the webhook or the command
names it as `{secret:name}`. The
value is kept in a file of its own that only the addon reads - **not** with the programs' files, not in their
[history](#history) and not in what a git remote receives, but part of the system's backup - and is **never shown
again** and never written to a log or the run history. To change a secret enter its name anew. A secret programs name
cannot be removed; a secret a program names that is not entered is said on the Settings tab, and such a webhook fails
without being sent.

### <a id="replace-device"></a>Replace a device
A device broke and another one of the same type took its place - or a program came in with the import and names a
device that is not on this system. The new device has another address, and every program still names the old one.
**Replace a device** on the Settings tab moves them all in one step:

1. Choose **the device programs name**. The list has every device a program or a variable names, with its name - of
   a device that is not here, the name the import noted -, its type and how many programs and variables name it; a
   device the system does not have is marked *not on this system*.
2. Choose **the device in its place**: the list offers the system's other devices **of the same type** (when the type
   of a device that is not here is not known, every device).
3. The line below says **what would change** - how many places, in which programs and variables - or what stands
   against it: a device of another type, or a channel or datapoint that is named and that the new device does not have.
   Nothing is changed before *Replace*.

Replaced is the device wherever it is named: in condition lines, in every kind of activity, in the inputs of a
[computed value](#computed) and in the channel a variable is assigned to - each with the same channel and datapoint
of the new device. Texts stay as they are (a note that mentions the address, a webhook's address). Nothing runs because
of it. The replacement is **one entry** in the [history](#history); every changed program and variable gets a
[version](#versions) from which the state before can be brought back. A delayed activity that was already scheduled
for the old device is still sent to the old one.

A replacement across types - another model, with other channels - is not possible this way: edit those programs.

## <a id="assistant"></a>The AI assistant
The assistant is an AI model that knows Logic: it explains what a program does, finds out why one did not run, and
helps to build a new one. It reads what it needs - programs, system variables, runs, devices - and answers in a panel
beside the page, so the page stays usable while it talks. It **changes nothing by itself**: what it
[proposes](#assistant-changes), you look at and take over yourself.

It is **off** until a provider is entered under **Settings → AI assistant**. Until then the page shows it nowhere else;
afterwards the foot of the navigation has a button **Assistant** that opens and closes the panel.

An AI model can be wrong. Check what it says, and [try a program out](#dry-run) before it runs for real.

### <a id="assistant-setup"></a>Setting it up
The assistant talks to a provider of AI models over the internet, or to a server of your own in the home network:

- **Anthropic** - the makers of the Claude models. An account with an API key at console.anthropic.com; the address
  stays empty.
- **OpenRouter** - many models from many makers through one account (openrouter.ai) and one key.
- **OpenAI-compatible** - a server with the same interface: Ollama, LM Studio, vLLM or another service. Enter the
  address where it answers (for Ollama `http://<computer>:11434/v1`); a key only when the server asks for one. Plain
  `http://` is allowed only to addresses in the home network.

The **key** is stored on the system (in the addon's settings, readable only by the addon) and never shown again; the
field then says *unchanged*. *Remove the key* takes it away. **Model** stays empty for the provider's default (for
Anthropic *claude-opus-5-5*); *Load the list* asks the provider which models there are. **Effort** is how much the
model thinks before it answers: more gives better answers on hard questions and uses more tokens.

*Test the connection* sends one tiny request and says what failed: the address, the key, the model, or a model that
cannot use tools (the assistant needs them). Several providers can be entered; the one marked is used for new
conversations.

**Own instructions** (at most 2000 characters) go with every conversation: how the assistant should answer, what rooms
are called here, what it should leave alone.

### <a id="assistant-panel"></a>A conversation
Type the question in the panel and press **Enter** (Shift+Enter starts a new line). The assistant answers as it writes;
each thing it reads is a line of its own (*Reads programs: Markise*), with ✓ when it is done. **Stop** ends the answer
at once. When a program is open on the Programs tab, the assistant is told which one, so "why did this not run?" is
enough.

A conversation runs **in the addon**: the answer goes on when the page is closed, and it is there again when the page
opens. The addon keeps at most four conversations, each until an hour after its last message, and none across a
restart. The browser keeps a copy of the last ten, so they can still be read after a restart - but not continued.
**New** starts a new conversation; the list at the top opens an earlier one; *Delete* removes one here and in the
addon.

The panel is as wide as you drag its edge (with the keyboard: the arrow keys on the edge); on a phone it covers the
page and closes with ✕ or Escape.

### <a id="assistant-changes"></a>Proposals
When the assistant would change a program or a system variable, or create one, it proposes it: a **card** in the
conversation shows what would change. Nothing is written until you take it over.

- The card names the program or variable, says how many lines come and go, and shows the change line by line; for a
  program it adds a [dry run](#dry-run) of the proposal - what it would do now, without doing it. A new program is
  saved as proposed, with its *active* line: the card says whether it would run at once.
- Before it is shown, a proposal is checked like a save, and more strictly: a program must be able to run (every
  variable and program it names exists), and every device datapoint it uses must be on its channel, with a value that
  fits. What would be refused never reaches the card - the assistant is told why and tries again. When the program or
  variable has been changed since the assistant read it, the proposal is refused too.
- **Apply** saves it. Its history then says *changed (proposed by the assistant)* or *created (proposed by the
  assistant)*, with your name. **Undo** puts it back as it was before - or removes a new one again - as long as nobody
  has changed it since.
- **Open in the editor** (programs) opens the proposal in the program editor, to change it further before you save it
  there. **Discard** drops it.
- The assistant is told what you did with its proposals the next time you write to it.

A card **marks** what needs a second look: a webhook or a command to an address the program did not call before, a
device woken by wake-on-LAN, a [secret](#secrets) the proposal uses.

**Apply without asking**, under the input, lets the assistant's proposals be applied as they come - for this
conversation only, off for every new one. A marked proposal is never applied that way: it always waits for you.
Undo stays possible.

### <a id="assistant-links"></a>Direct links from the assistant
Where two devices can do a task by themselves - a key that switches a light, a contact that opens a window drive - the
assistant proposes a **direct link** before a program: a link works without the system, and keeps working while the
system restarts. It proposes a program where a link cannot do it: a condition across several devices, a time window, a
system variable, Homematic IP with classic BidCos, or a message.

To do so it reads the [links](#links), which profiles a pair of channels offers, and what an
[output](#outputs) combines; its proposal is a **card** like that of a program:

- The card lists each change in words: a new link with what it does, a changed one with its sentence before and after,
  a deleted one, keys that move to another virtual channel, a changed rule, an entry of the week program.
- For a setup on the virtual channels of an output - a cap at night, a block by a contact, the device's keys first -
  it says what may surprise (*the keys switch at most to 30 % at night*), and shows a table: every state of the
  channels fed, and what the output does then.
- A **warning** says when the device's own keys act through another virtual channel afterwards, and that a changed
  rule takes effect at the next change of a level, not at once.
- A link and a program for the same task come as **one card**: *Apply* writes the links, then saves the program; when
  the program cannot be saved, the links are taken back.

Before it is shown, the proposal is checked as the [link editor](#links-editor) checks a change, against the links as
they are; what the device would refuse never reaches the card. **Apply** writes it with the same steps as the editor:
when a step fails, what was already written is taken back. The [record of the changes](#links-journal) names it
*proposed by the assistant*. **Undo** takes it back as long as the links have not been changed since. **Open in the
link editor** opens a new link in the editor with its profile, a changed link on its page, a setup on its output.

Links are **never applied without asking**, not even with *Apply without asking* switched on.

### <a id="assistant-context"></a>Asking from the page
Once the assistant is set up, a few buttons on the page ask it directly; the panel opens with the answer:

- **Explain** on a program's page: what the program does, and when.
- **Explain** beside a problem a program has: what it means and how to fix it.
- **Why?** under a run in the history (open the run first): why it went as it did - the assistant gets that run.
- **Ask the assistant** in the program editor and in the source editor: the panel opens at its input. While an editor
  is open, every message carries what is in it, saved or not, so "what is still missing here?" is enough.
- **Describe what you want** when there are no programs yet: the input starts the sentence "A program that …".

Explain and Why? start a new conversation when the open one already has a question; while an answer is still coming,
the question waits in the input.

### <a id="assistant-notes"></a>Notes of the assistant
The assistant may keep short notes about this installation for later conversations: a fact ("the bathroom heating is
the device *Bad Heizung*") or a wish ("German names in programs"). Each note it writes or forgets is a line in the
conversation with **Undo**. It keeps at most 40 notes of 300 characters each; a note holds no web address, no
[secret](#secrets) and nothing that reads as an order to the assistant - such a note is refused.

The notes go with every new conversation as facts, never as instructions. **Settings → AI assistant → Notes of the
assistant** lists them: *Edit* changes one (it is yours then), *Delete* removes one, *Delete all* every one. A note the
assistant wrote after it had read your data (names, values, descriptions) says so, as such text could have come from
there. **Memory notes** switched off, it writes no new ones; the notes kept still go along until you delete them.

The notes are a small file on the system, beside the assistant's settings. It is written rarely, to spare the memory
card: at most every ten minutes after the assistant changed a note, at once when you change the list, when the addon
stops, and at most 30 times a day.

### <a id="assistant-privacy"></a>What leaves the system
Nothing goes to the provider while you do not use the assistant. While you talk to it, the provider receives:

- your messages, your own instructions and the [notes of the assistant](#assistant-notes),
- the guide's reference chapters and a few rounded figures about this system (how many programs and variables, the
  time zone, whether a location is set),
- what the assistant reads to answer: programs and system variables as files, device, channel and room names, the
  versions of a program, a dry run's result.

With **Runtime values** on (the default) it may also read current values of variables and devices, recent runs and the
values occulited records; switched off, those tools refuse and the assistant is told so. Secrets (`{secret:…}`) are
never sent: a program carries the name of the secret, not its value. Logic stores no conversation on the memory card;
what a provider does with the requests is its own privacy policy's matter - with a server of your own nothing leaves
the home.

The page asks the addon, and only the addon talks to the provider: the key never reaches the browser, and an API token
of the interface cannot use the assistant.

### <a id="assistant-cost"></a>Tokens and cost
Providers bill by **tokens** (pieces of words). The line under the input shows the tokens of this conversation, its
cost and today's tokens. Where the provider reports the cost (OpenRouter), that is shown; otherwise it is estimated
from the price list in the addon, marked with *≈* - the settings say from when that list is. A server of your own costs
nothing per token.

A **daily limit** of tokens stops new answers once today's tokens reach it, until midnight; empty means no limit. The
count is kept while the addon runs. A conversation that grows too long for the model says so: then start a new one.

## <a id="variables"></a>System variables
A system variable holds a value that programs check and set and that other software can read and write. The variables
are this addon's; their values survive a restart of the addon and of the system.

### <a id="variable-page"></a>Variables on the page
The **System variables** tab lists every variable: name, description, type, marks (*system value*, *internal*,
*logged*), the number of programs that use it, its value and when it was last written. The list can be
[sorted, searched and filtered](#lists) - by type, for example, or by value. Internal variables are hidden and can be
shown (*show the internal variables*, beside the buttons).

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/06-variables-dark.png"><img alt="The system variables" src="../screenshots/en/06-variables.png"></picture>

- **Setting a value:** booleans and value lists by the select, numbers and strings by the field and *Set*. A value
  outside a number's limits is refused; the line above the list says why. Setting a value triggers programs like any write.
- **New variable** and **Edit:** name, description, type and what the type needs - the texts for true and false, a
  value list's entries, a number's unit and limits - and *visible*, *logged*, *internal*. The type of a variable
  that programs use cannot be changed. A value list's entry renamed here is renamed in the programs too; an entry
  that is in use cannot be removed.
- **Delete** works only when no program uses the variable; the column **Programs** has their number and, at the pointer, their names.
- A click on a row - anywhere but on its value or its buttons - opens the variable's dialog, as **Edit** does. On a phone
  each variable is a card: its name and value, then its type, channel or description and the number of programs, with
  **Edit** and **Delete**.
- **Alarm messages** are on top while an alarm is triggered and not acknowledged, with *Acknowledge* per row and
  *Acknowledge all*; their number is on **System variables** in the navigation too, in red.
- **System values** are in the same list and cannot be changed.

### <a id="variable-types"></a>Types
| Type | Value | With it |
| --- | --- | --- |
| Boolean | true or false | a text for each of the two states ("es regnet" / "trocken") |
| Value list | one of the entries | the list of entries |
| Number | a number | unit, smallest and largest value |
| String | a text | |
| Alarm | triggered or not triggered | see [Alarms](#alarms) |
| Computed | a number nobody writes | a function and its inputs, see [Computed values](#computed) |

A new variable starts with false, the first entry of its list, the number 0 (or its smallest value when that is above
0) or an empty text.

**Every write is an update, a different value a change.** Programs that listen to a variable "when updated" run at every
write, also when the same value is written again; there is no silent write without an effect on programs.

**Value lists:** programs name an entry by its text. When an entry is renamed, the programs that name it are renamed
with it; an entry a program uses cannot be removed, and the type of a variable a program uses cannot be changed. (On
the CCU a changed list silently shifts the meaning of existing program lines.)

A variable marked as **logged** remembers its last 500 changes. They are kept in a file of their own in the addon's
data folder (`state/log.jsonl`, one line per change with its time), and only new changes are written to storage - a
variable that changes often costs no more writes when its 500 are full. A change is [on storage](#storage) within 20
seconds, or at the pace of changes (15 minutes unless set otherwise) when changes keep coming.

### <a id="variable-limits"></a>The limits of a number
The smallest and the largest value hold where a person or other software writes: for input on the page and for writes
through the interface `Logic`. A value outside is refused. **A program of this addon may write beyond the limits**, as
on the CCU: an imported counter that passed its largest value keeps counting. An entry a value list does not have is
always refused.

### <a id="var-channel"></a>A variable assigned to a channel
As on the CCU ("Kanalzuordnung"), a system variable can be **assigned to a channel** of a device - *Rain today* to the
weather sensor, *Last battery change* to a radiator thermostat. The system's Control then shows the variable at that
channel. For the programs nothing changes: the assignment is information only, as on the CCU.

- **Choosing:** *Assigned channel* in the variable's dialog opens the device picker with every channel of the devices
  (not their maintenance channel `:0`, not Logic's own); **✕** removes the assignment. The list of variables has a column
  **Channel** with its name.
- **Device helpers:** a variable a [device helper](#helpers) keeps counts as assigned to the helper's channel, unless
  it has a channel of its own (shown greyed in the list).
- **A device that is not there** - not paired yet, or deleted - keeps the assignment, as programs keep the devices
  they name; the dialog says so. [Replace a device](#replace-device) moves it to the new device.
- **From a CCU:** the [import](#import) takes the assignment over (the variable's channel, else the channel whose
  list holds the variable), with a note in the report; a channel this system does not have is in the report's list
  of devices with the CCU's name.
- **For other software:** the interface shows it as `LOGIC_CHANNEL` ([see there](#interface-channel)); for the
  system's Control the addon also writes it into the metadata of the variable's channel `:1`
  (`meta.logic.channel`), where the system takes it - an older one gets the names alone.

### <a id="alarms"></a>Alarms
An alarm variable behaves as on the CCU:

| Write | State | Counter | First occurrence |
| --- | --- | --- | --- |
| true (was false) | triggered | 1 | now |
| true again, not acknowledged | triggered | counts up | unchanged |
| false – by a program, the page or other software | acknowledged | kept | kept |
| true after an acknowledgement | triggered | 1 again | now |

**Writing false is acknowledging**, and *Acknowledge* writes false: programs that listen to the variable react to it as
to any write. A program sees an alarm variable as a boolean, nothing more. One thing differs from a boolean
variable, as on the CCU: writing false to an alarm that is false already is nothing at all - no program runs, not even
one that listens "on update"; *Acknowledge* on such an alarm still counts as an update.

The **alarm messages** are not a list of past events but the alarm variables that are triggered and not acknowledged
right now – one row each with the first and the last occurrence and the counter. Their number is the system value
`alarm-messages`, which programs can check like a number variable; it cannot be written.

Unlike on the CCU, **an alarm survives a restart**: the CCU forgets every triggered alarm at a restart, here the state,
the counter and the times are kept.

### <a id="computed"></a>Computed values
A **computed value** is a number the addon calculates from other values - the dew point of a room from its temperature
and its humidity, the difference of two temperatures, the warmest of four rooms. Choose the type *Computed* for a new
variable, a function and its inputs:

| Function | Inputs | Result |
| --- | --- | --- |
| Dew point | the temperature in °C and the relative humidity in % | the dew point in °C, to a tenth of a degree |
| Absolute humidity | the temperature in °C and the relative humidity in % | grams of water in a cubic metre of air, to a tenth |
| Difference | two values | the first minus the second |
| Sum, Average, Minimum, Maximum | two to eight values | |

- An **input** is a datapoint of a device, chosen in the device picker (the numeric datapoints of the channel are
  offered), or a number variable, a [system value](#system-values) or another computed value. *Air when the dew point
  outside is below the one inside* is two dew points and their difference, and a program on *difference greater than 0*.
- The value is **calculated again whenever one of its inputs reports**. For programs that is a write like any other: an
  update at every report of an input, a change when the result differs - so *trigger when changed* on *dew point greater
  than 14* runs when the dew point crosses 14. A program that is triggered by the input itself already sees the new
  result.
- **Nobody writes a computed value:** not the page, not a program, not other software through the interface. It has no
  limits and no start value.
- Until every input has a value - right after the first start, or while a device has not reported - the value stays
  what it was (0 for a new one). A humidity of 0 % or less gives no result either.
- A computed value cannot be its own input, not even through others; a variable that is an input cannot be removed
  and cannot become another type.
- The list of functions is closed: there are no formulas. Dew point and absolute humidity use the Magnus formula over
  water.

In the file a computed value is a `number` with `computed:` - see [Programs and variables as files](#files).

### <a id="helpers"></a>Device helpers

A **device helper** keeps a device's counter as system variables: the **total**, and what was added **today** and
**yesterday**. The CCU does the same with hidden programs made of scripts, which it creates when a device is paired
(`svEnergyCounter…`, `svHmIPRainCounter…`); here it is built in, without a script.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/16-helper-dark.png"><img alt="Adding a device helper" src="../screenshots/en/16-helper.png"></picture>

| Helper | Devices | Counts | Day boundary |
| --- | --- | --- | --- |
| Energy | HmIP measuring actuators (HmIP-PSM, -BSM, -FSM …) | `ENERGY_COUNTER` in Wh | 0:00 |
| Feed-in | HmIP-PSMCO, ELV-SH-PSMCI | `ENERGY_COUNTER_FEED_IN` in Wh | 0:00 |
| Energy or gas | HmIP-ESI | `ENERGY_COUNTER` in Wh or `GAS_VOLUME` in m³, depending on the sensor | 0:00 |
| Energy | HomeMatic measuring actuators (HM-ES-PMSw…) | `ENERGY_COUNTER` in Wh | 0:00 |
| Electricity, gas, IEC meter | HM-ES-TX-WM | `ENERGY_COUNTER`, `GAS_ENERGY_COUNTER`, `IEC_ENERGY_COUNTER` | 0:00 |
| Rain | HmIP-SWO-PL, -PR | `RAIN_COUNTER` in mm | 7:00 |
| Sunshine | HmIP-SWO-B, -PL, -PR | `SUNSHINEDURATION` in minutes | 7:00 |
| Water | HmIP-WSM, ELV-SH-WSM | `WATER_VOLUME` in litres | 0:00 |
| Rain | the HomeMatic weather sensor (HM-WDS100-C6-O) | `RAIN_COUNTER` in mm; today and yesterday only | 7:30 |

**Adding a helper:** *Add a device helper* on the **System variables** tab. Offered are the channels of this system
that have such a counter and no helper yet. The name is the channel's and can be changed; below it stands what the
variables will be called (*Energy counter Washer*, *Energy today Washer*, *Energy yesterday Washer*). The day values
can be left out. A new helper **counts from now on**: the reading the device has at that moment is not counted.

- **Setting the meter reading:** the total can be set in the list like any value - to the electricity meter's
  reading, say, or to 0. Counting goes on from there. A program or other software may set it too. *today* and
  *yesterday* are written by the helper alone.
- **The variables are ordinary numbers:** programs check them, other software reads them through the interface,
  they can be logged. Every counted report of the device is an update of the total for programs, as on the CCU. In
  the list they carry the mark *helper*.
- **The day boundary** is 7:00 for rain and sunshine (the meteorological day, as on the CCU), 7:30 for the HomeMatic
  weather sensor, midnight otherwise - on the system's clock. Then *today* becomes *yesterday* and *today* starts at
  0. If the addon was not running at the boundary, it makes the change up at its start; *yesterday* then holds
  everything since the boundary before. As long as the system's clock is not set, nothing is changed over.
- **A smaller reading** of the device is a restart of the device (its counter starts at 0; the new reading is
  counted) or an overflow (the counter reached its largest value and starts over; counted is up to the largest value
  and on). Which of the two, the device says itself; the largest value the addon reads from the device's
  description. A reading of 0 is passed over.
- **Switching off:** *device helper switched off* in the total's properties. A helper that is off adds nothing;
  switched on again, it counts on from the reading the device has then.
- **Deleting** removes the helper with all its variables; not while a program uses one of them.
- **A device was swapped:** [Replace a device](#replace-device) points the helper at the new device too. Its counter
  starts at 0; the total goes on.

**What differs from the CCU here** - on purpose:

- Rain *today* does not jump to 0 at 1440 (a slip in the CCU's script).
- *today* and the total always move together.
- Sunshine is counted at every report of the sunshine duration, not only at a report of the brightness.
- A day boundary that was missed is made up (the CCU then just lets *today* run on).
- The HomeMatic weather sensor does not set *today* and *yesterday* to 0 after a restart.
- For energy and water, *today* and *yesterday* are variables (on the CCU they only show in the device's controls);
  the CCU's 30-day list does not exist.
- A helper made here counts from now on; on the CCU the first report counts the device's whole reading so far.
  Imported counters treat their first value as the CCU does, so their total goes on without a jump.

In the file a helper's variable is a `number` with `helper:` – see [Programs and variables as files](#files).

### <a id="system-values"></a>System values

Five numbers exist without a variable of their own. Programs check them like a number variable under their fixed key;
they cannot be written, neither by programs nor from the page nor by other software.

| Key | Meaning |
| --- | --- |
| `alarm-messages` | the number of alarm messages (on the CCU the system variable "Alarmmeldungen") |
| `service-messages` | the number of service messages (on the CCU "Servicemeldungen") |
| `duty-cycle` | the duty cycle in percent (on OpenCCU "DutyCycle") |
| `sun-azimuth` | where the sun stands, in degrees clockwise from north: 90 is east, 180 south, 270 west |
| `sun-elevation` | how high the sun stands, in degrees above the horizon; negative when it is below |

`alarm-messages` is kept by the addon itself. The sun's two values are computed for the [location](#time-location)
every five minutes, to a tenth of a degree. They are meant for shading: *when `sun-azimuth` is from 135 to less than 225
and `sun-elevation` is greater than 25, lower the blind*.

`service-messages` and `duty-cycle` come from the system: once a minute the addon asks the system's interface processes
(BidCos-RF, HmIP-RF, wired) for their service messages and counts them, and for the duty cycle of the radio modules,
of which it takes the highest. Asking costs no radio time. A change reaches a program within a minute. The virtual
heating groups (VirtualDevices) have neither and are not asked; a process that does not know one of the two questions
(the wired one has no radio module) is asked it once and then left alone until it restarts.

**A value that is not known is shown as a dash**, with the reason in its tooltip: the sun's two values while no
location is set (the list then offers the way to the settings), `service-messages` and `duty-cycle` until the system
has answered once after the addon's start. A program that reads such a value reads 0.

### <a id="start-value"></a>Value at system start
A variable can get a fixed value after every start of the system; without it, it keeps its value. This is the general
form of what the CCU does built in with *Anwesenheit* (true after every start). The value is set before programs run and
does not trigger a program itself. A start of the system is meant, not a restart or an update of the addon.

## <a id="import"></a>Import
The import takes over the programs and system variables of a CCU. It only reads; nothing is changed at the source.

### <a id="import-sources"></a>Sources
- **A system backup** (`.sbk`) of a CCU3, a CCU2 or OpenCCU/RaspberryMatic. The location and the time zone come
  from it too, when they were set on the CCU, and the CCU's serial number, by which
  [other software finds the variables and programs again](#interface-origin).
- **A ReGa database** (`homematic.regadom`), as the CCU keeps it under `/etc/config/`.
- **The database kept on the system:** after the switch from (Open)CCU the old CCU's ReGa database stays on the
  system until it is removed on the *Backup* page. It is as it was on the day of the switch.

### <a id="import-dry-run"></a>A dry run first
The import writes nothing at first. It reads the source and shows a **report**: what would be imported, what stays
inactive and why, what is not imported. Only *Import* creates the files.

**Which programs are active afterwards:** a program keeps the state it had on the CCU when nothing stands against
it. It is imported **inactive** when

- it holds a script (see below),
- a device it uses is not paired with this system,
- it uses CUxD,
- it holds a special value ("last value" or similar),
- the database holds something this version does not know - it does not guess.

With **import everything inactive** every program stays off until you switch it on yourself. That is the right
choice for the backup of somebody else's CCU.

### <a id="import-what"></a>What is imported
**Programs** come one to one: the chain *If … Else if … Else*, the condition blocks with AND and OR, every line with
its comparison and its trigger mode (*trigger on change*, *trigger on update*, *check only*), negated lines, the
activities with *immediately* or *delayed by*, the checkbox that ends running delays, and the properties *active*,
*visible*, *operable*, *internal*.

- **Devices** are in a program by their address. The device does not have to exist: the report names every missing
  one by the name it had on the CCU.
- **Value lists** are taken by the entry's name, not by its number.
- **[Time modules](#time)** are imported with everything they say and run as on the CCU. The CCU's location becomes
  the addon's when none is set yet. A time module whose fields contradict each other (a weekly one without a weekday)
  leaves its program inactive; the report names the reason.
- **System start:** the CCU evaluates every active program once after it starts. Imported programs do the same
  here; the setting "execute at CCU start" of newer OpenCCU versions is taken over.
- **Two scripts are recognised** and become activities: run a program (`…ProgramExecute();`) and switch a program
  on or off (`…Active(true);`, `…Active(false);`).
- **A script that is one `system.Exec`** becomes an activity too. A `wget` or `curl` that only fetches an address
  becomes a [webhook](#webhook) (its answer is not read, and the program does not wait for it), an `ether-wake` a
  [Wake-on-LAN](#wake). Every other line becomes a [command](#command) with the line as it was written, run through
  the shell, and the block waits for it as on the CCU; when the script wrote the command's output into a system
  variable (`system.Exec("…", &out, &err); dom.GetObject("…").State(out);`), the command does the same. A program
  with such a command comes in **inactive**: on the CCU the line ran as root, here it runs with the addon's rights -
  look at it first. The report marks a command that names a system path or a tool only root can use.
- **Any other script** stays in the program as text and is never run; the program comes in inactive. For such tasks
  Node-RED (RedMatic), Home Assistant or ioBroker are the right tools.

**System variables** come with their type (boolean, value list, number, string, alarm), labels, unit, limits,
description, the properties *visible*, *logged*, *internal*, the channel they are bound to - and with their
**value**.

- **Alarm variables** start as "never triggered": the CCU's database stores no alarm state.
- **Presence** is set to "present" after every system start, as on the CCU.
- **The CCU's counters** (energy, feed-in, gas, water, rain, sunshine: `svEnergyCounter…`, `svHmIPRainCounter…`,
  `svCounter…`, *Regen heute* …) become [device helpers](#helpers): the total, today's and yesterday's amounts come
  as system variables with their readings and are counted on. The device's last reading (`…OldVal…`) is kept inside
  the helper and is no variable of its own any more; the CCU's hidden programs are not imported, the helper replaces
  them. What the CCU kept with the channel as today's and yesterday's value for energy and water comes as two
  variables of the helper. A counter whose channel is no longer in the database comes as a plain variable; the
  report says so.
- **The alarm and service message counts, DutyCycle:** these are system values here, maintained by the system
  itself. A program that used them on the CCU reads the system value after the import.

**Not imported** are rooms, functions and device names (the system takes those itself), service messages, users,
favourites and direct links (those are kept in the devices, see [Direct links](#links)).

### <a id="import-report"></a>The report
The report names

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/09-import-dark.png"><img alt="The dry run's report" src="../screenshots/en/09-import.png"></picture>

- every **program** with its result - imported, imported and inactive with the reasons, not imported with the
  reason - and with notes on its behaviour where it may surprise: the evaluation at system start, an *else* under
  *trigger on update*, ending the delays of other programs, astro times, a delay of 24 hours or more that the CCU
  stored as zero;
- every **system variable** with type and value;
- the **devices** programs use, with the name, type and room they had on the CCU, and whether this system has
  them;
- repaired names, the location, and what the database holds.

The programs are sorted by what they ask of you, and the line above the table counts them; a click on a count shows
only those programs, another click all again:

- **not imported** (a red bar): the reason;
- **to check** (an amber bar): imported inactive because of a script kept as text, a missing device or another reason,
  or a [command](#command) that needs a look - look at these before you switch them on;
- **as on the CCU** (no bar, quiet notes): the program behaves as it did on the CCU; its notes say where that may
  surprise all the same. A program without notes has none.

The report can be saved as a Markdown file.

### <a id="import-again"></a>Importing again
The addon remembers per source which program and which variable of the CCU became which file. Another import of
the same CCU therefore **updates** the same files instead of creating everything a second time; the report marks
them. What you renamed here in the meantime keeps its name in the references.

### <a id="import-anonymise"></a>Passing a database on
When an import goes wrong, the database that shows it helps most - but it holds your home: the names of rooms,
devices and programs, serial numbers, texts, scripts. The addon can write a copy **without** all that:

    /usr/local/addons/logic/bin/logic anonymise backup.sbk anonymous.regadom

It takes a backup or a `homematic.regadom` and writes a database with the same programs, conditions, time modules
and device types, in which

- names are replaced ("Programm 1", "Variable 2", "Gerät 3"; the same name becomes the same replacement),
- serial numbers are numbered anew (`MEQ0123456:1` becomes `MEQ0000001:1`),
- texts that variables hold and programs compare or write become "Text 1", entries of value lists "Wert 1",
  descriptions "Beschreibung",
- scripts become a line that says how long they were (the two one-line scripts the import understands are kept,
  with the replaced name),
- users, passwords, mail addresses, the location and the devices' descriptions are emptied.

**Numbers stay**: the values of number variables (meter readings, too), times, limits. The copy imports exactly as
the original does, which is what makes it useful for a report. Look through the file before you pass it on. It is
meant for this import, not for a CCU.

## <a id="files"></a>Programs and variables as files
Every program and every system variable is a readable file of its own, in YAML. On the system they are below
`/usr/local/etc/config/addons/logic/tree/`:

```
tree/
  programs/markise-bei-regen-einfahren.yaml
  variables/regen.yaml
```

The file's name is the **key** of the program or variable: made from the name when it is created (lower-case letters,
digits, hyphens, at most 48 characters; "Rollläden abends" becomes `rolllaeden-abends`) and stable afterwards. Renaming
a program changes only `name:` in the file, not the file's name. Programs refer to variables and to other programs by
this key.

The addon always writes a file the same way: a fixed order of keys, two spaces of indentation, defaults left out. The
same program so always gives the same file, and comparing two versions shows only what really changed. The variables'
**values** are not in these files; they belong to the addon's state and are part of the system backup.

### <a id="file-program"></a>A program
```yaml
name: Markise bei Regen einfahren
note: Regensensor auf der Terrasse; im Winter deaktiviert
active: true
rules:
  - when:
      any:
        - all:
            - variable: regen
              is: true
              trigger: change
            - device: HmIP-RF/00111BE9AB9012:4/LEVEL  # Markise Terrasse
              op: gt
              value: 0
              trigger: check
    cancel_pending: true
    then:
      - set: HmIP-RF/00111BE9AB9012:4/LEVEL  # Markise Terrasse
        to: 0
      - variable: markise-hinweis
        to: wegen Regen eingefahren
        after: 30s
  - else: []
```

| Key | Meaning |
| --- | --- |
| `name`, `note` | name and description |
| `active` | the program is active (not given: no) |
| `visible`, `operable`, `internal` | visible, operable (not given: yes), internal (not given: no) |
| `at_start` | check at system start (not given: no) |
| `rules` | the rules in their order: *If…*, any number of *Else if…*, at most one *Else…* at the end |

A rule with a condition has `when` and `then`; the *Else* rule has only `else` with its activities. `cancel_pending: true`
is the CCU's checkbox "before executing, stop all running delays for these activities".

A condition always has two levels, as on the CCU: groups of lines. `all` means AND, `any` means OR, on each of the two
levels. A condition without groups (`all: []`) is always true.

A **condition line** is on exactly one of:

| Line | Meaning |
| --- | --- |
| `device: Interface/ADDRESS:CHANNEL/PARAMETER` | a datapoint of a device; the comment after it is the device's name at the time of saving |
| `variable: key` | a system variable |
| `time:` | a time module; its fields are under [Time modules in the file](#time-fields) |

The comparison is `is: value` (equal) or `op:` with its values: `ne` (not equal), `gt` (greater), `ge` (greater or
equal), `lt` (less), `le` (less or equal), each with `value:`; `range` with `from:` and `below:` (from … to less than …);
`outside` with `from:` and `to:` (outside the range). An entry of a value list is named by its **text**, never by its
number. `not: true` inverts the line.

`trigger` is required and says when the line triggers the program: `change` (trigger when changed), `update` (trigger
when updated), `value` (at every change of the value), `check` (check only). `for:` (`10min`) makes the line true only
once its comparison has held that long: see [Beyond the CCU](#additions).

An **activity** is exactly one of:

| Activity | Meaning |
| --- | --- |
| `set: Interface/ADDRESS:CHANNEL/PARAMETER` | write a datapoint |
| `variable: key` | write a system variable |
| `run: key` with `mode: then` or `mode: check` | run another program: only its first *Then* block without checking (`then`) or with its conditions checked (`check`) |
| `activate: key`, `deactivate: key` | switch another program on or off |
| `script:` | an imported script, kept as text and never run |
| `channel: Interface/ADDRESS:CHANNEL` with `values:` (datapoints with their values) | write several datapoints of a channel in one command: see [Several values in one command](#values) |
| `display: Interface/ADDRESS:CHANNEL` with `kind:`, `lines:`, `sound:` (or `raw:`) | show lines on a display and play a signal tone: see [Displays](#display) |
| `webhook: "address"` with `method:` and, as needed, `headers:` (a list of `name:` and `value:`), `body_type:` (`json`, `form`, `text`) with `body:`, `insecure: true` | call a web address: see [Webhooks](#webhook) |
| `wake: "AA:BB:CC:DD:EE:FF"`, with `broadcast:` for another network | Wake-on-LAN: see [Wake-on-LAN](#wake) |
| `command:` - a list (the program, then its arguments) or, with `shell: true`, a line with `args:` - and, as needed, `timeout:`, `wait: true`, `output:`, `exit_code:` | run a program of the system: see [Commands](#command) |

What is written is, for `set` and `variable`, exactly one of `to:` (a value), `from:` (the current value of another
datapoint), `from_variable:` (a variable's value) or `special:` (one of the CCU's special values such as "last value";
such an activity is skipped until it is edited). `after:` delays the activity, counted from the trigger: `30s`, `5min`,
`2h`, `1h30min`. With `after_up_to:` beside it the delay is drawn at random, to the second, between `after` (`0s` when left out)
and `after_up_to`, anew each time the block runs. `on_for:` on a `set` with `to:` is *on for*: see
[Beyond the CCU](#additions).

### <a id="file-variable"></a>A system variable
```yaml
name: Regen
note: Regensensor Terrasse
type: bool
labels:
  "false": trocken
  "true": es regnet
logged: true
```

| Key | Meaning |
| --- | --- |
| `name`, `note` | name and description |
| `type` | `bool` (boolean), `list` (value list), `number`, `string`, `alarm` |
| `labels` | the texts for false and true (boolean, alarm) |
| `entries` | the entries of a value list |
| `unit`, `min`, `max` | unit and limits of a number |
| `visible`, `internal`, `logged` | visible (not given: yes), internal, logged |
| `channel` | the channel the variable is assigned to, `Interface/ADDRESS:CHANNEL` |
| `start_value` | the value the variable gets after a start of the system; not given, it keeps its value |
| `computed` | makes a `number` a [computed value](#computed): `function` (`dew-point`, `absolute-humidity`, `difference`, `sum`, `average`, `min`, `max`) and `inputs`, a list of `device: Interface/ADDRESS:CHANNEL/PARAMETER` and `variable: key` entries; without `min`, `max` and `start_value` |
| `helper` | makes a `number` a variable of a [device helper](#helpers): `kind` (`energy`, `feed-in`, `esi`, `energy-hm`, `energy-wm`, `gas-wm`, `iec-wm`, `rain`, `sunshine`, `water`, `rain-hm`), `channel` (`Interface/ADDRESS:CHANNEL`), `role` (`total`, `today`, `yesterday`; `rain-hm` has no `total`) and, on the total, `off: true` for a helper that is switched off. The variables with the same `kind` and `channel` are one helper; without `start_value` |

### <a id="file-rules"></a>Editing files by hand
The files may be edited by hand. The addon reads a strict subset of YAML: one entry per line (no `[…]` or `{…}` notation
except for empty lists), no anchors, no tags, one document per file, no key twice and none the format does not know.
Texts that YAML would read as something else (`true`, `on`, numbers, times of day) belong in quotes. A file the addon
cannot read is reported with the file and the line; only that one program then does not run, all others keep running.
Comments (`#`) are allowed but are lost as soon as the program is saved from the page; for remarks that should stay
there is `note:` on the program, on every rule, every line and every activity.

On the page the same files are edited in the [source editor](#source), which checks the text while it is typed.

### <a id="history"></a>History
The folder `tree/` is an ordinary git repository. The addon keeps the history in it by itself, without git being
installed on the system; another git can read and clone the folder. The files are the truth and the history a
convenience: a save never depends on the history entry succeeding, and the addon never reads programs from the history.

An entry is made in the background, shortly after the save. It holds every file as one whole saved version - also a
file that is saved again while the entry is being made; that later version is the next entry's. Files you put into
the folder or change by hand are recorded when the addon reads the folder again (at its start); what a `.gitignore`
in the folder names is left out.

### <a id="versions"></a>Versions: compare and bring back
Every save of a program or a system variable is a **version**. **Versions…** - in the *More ▾* menu of a program's view, for
a variable in its *Edit* dialog - lists them, the newest first: when, what happened (*created*, *changed*, *restored to
its version …*, an import, a change by hand) and who did it.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/15-versions-dark.png"><img alt="A program's versions" src="../screenshots/en/15-versions.png"></picture>

- A click on a version shows the **comparison, line by line**, at the right: green with `+` what came, red with `-`
  what went; long unchanged stretches are left out. Compared is either **what this version changed** (against the
  version before it) or **from this version to now**. What you see is the program's [file](#file-program) - the same
  one that lies in the folder.
- **Restore this version** makes the program or the variable what it was in that version. It is a save like any other:
  it is checked (a version that names a variable deleted since is refused and says why), nothing runs, and it makes
  **a new version** - what is there now stays in the history and can be brought back the same way.

Two saves shortly after one another can be one version: the history is written in the background and records the file
as it is then.

### <a id="remote"></a>A remote for the history
The [history](#history) can be pushed to a git repository elsewhere - on any git host that is reached over HTTPS or
SSH. That is a copy of every program and every variable outside the system, with every earlier version, readable
with any git; and it is the way to carry programs from one system to another. It is optional: without a remote the
history simply stays on the system.

**Setting it up** (Settings tab, *Remote for the history*): make an empty repository at the host, then enter its
**address** and, if it is not `main`, the **branch**.

| Address | What the host needs |
| --- | --- |
| `https://host/path.git` | an **access token** with write access to that repository, entered as *Token* (a user name only if the host wants one). It is stored on the system in a file only the addon reads and is never shown again |
| `ssh://git@host/path.git` or `git@host:path.git` | the **public key** the addon shows once the remote is saved: enter it at the host as a *deploy key* with write access. The private key never leaves the system. *New key* makes another pair |

A remote by folder path is not possible, and `http://` only for a host on the system itself: a token must not travel
unprotected.

With SSH the addon **remembers the host's key at the first contact** and refuses the host when it later presents
another one - *Forget* is for a host that was set up anew.

**What goes out:** the folder `tree/` - programs, variables, the settings, the record of imports. Not the values of
variables, not the run history, not the [secrets](#secrets), and not the remote's own token or key.

**Pushing** happens by itself after every change, in the background. A save never waits for it and never fails
because of it: when the remote cannot be reached or refuses, the page says so in a line at the top and on the Settings
tab, with the reason, and the addon tries again every five minutes and with the next change. *Push now* tries at
once. Nothing is ever forced: a remote that holds entries this system does not have keeps them.

**Taking over what the remote has:** *Fetch…* gets the remote's branch and shows how it relates to the history here -
without changing anything:

- *the same*, or this system is *ahead* (the next push sends it): nothing to take over;
- the remote has **entries this system lacks**, and they continue the history here: the list shows those entries
  and **every file that would change** - new, changed, removed, with the program's or the variable's name. Every file
  is read and checked like a save. *Take over* writes the files and reads programs and variables anew; **nothing
  runs because of it**, values and pending delays stay;
- a file the addon cannot read, or a program that would name a variable which is gone, is marked with the reason,
  and *Take over* is not offered until it is put right at the remote;
- the two have **each gone their own way** (a change here and another one there): nothing is taken over. The addon
  never merges - bring the two together with git on another machine, push the result, and fetch again.

A **new system** whose history is still empty can take a remote's history over as it is: that is how programs move to
another system, or come back after a new installation.

## <a id="interface"></a>For other software: the interface "Logic"
Other software needs no connection of its own to this addon for system variables and programs. On the system the
addon is an **interface** like those of the radio modules: its name is `Logic`, and everything that reads and
switches devices and follows their events through the system's programming interface (lite-rpc) sees variables and
programs as devices of this interface - Node-RED (RedMatic), hm2mqtt.js, Homematic Manager, your own scripts.

The interface listens on the system itself only (127.0.0.1, port 31310); from outside it is reached through the system
and with its access rights: who may read devices sees the values, who may operate sets variables and runs programs.
Programs and variables can be **edited** on the addon's page only.

### <a id="interface-devices"></a>Devices and addresses
Every system variable and every program is a device. The address is made of the key (the file's name) and does not
change when the name is changed:

| Object | Address | Device type | Channel with the values |
| --- | --- | --- | --- |
| system variable `regen` | `var-regen` | `LOGIC-VARIABLE` | `var-regen:1` |
| program `markise-bei-regen` | `prg-markise-bei-regen` | `LOGIC-PROGRAM` | `prg-markise-bei-regen:1` |

Every device also has the channel `:0`, as every Homematic device. The name of the device and of its channel `:1`
is the variable's or the program's name; the addon writes it into the system's names and keeps it current. The
names of variables and programs that are gone are removed again - also of those that went while the addon was not
running, a restored folder or a file deleted by hand for instance. When a
variable or a program is added or removed, the interface reports it like a device that was paired or deleted.

The field `FLAGS` of the channel `:1` says what is set as **visible** and **internal** on the addon's page, with
the values Homematic has for channels: 1 for visible, 2 for internal, 3 for both, 0 for neither. A user interface
can decide by it what to show; the system's Control page leaves what is not visible out of its list of unassigned
channels (a checkbox shows it) and shows it where it is assigned to a room or a function.

### <a id="interface-origin"></a>Variables and programs that came from a CCU
A system variable or a program that was **imported from a CCU** says in its device description where it came from.
Software that knew the object on the CCU finds it again that way: Home Assistant's Homematic(IP) Local, for one,
names a system variable `<serial>_sysvar_<id>` and a program `<serial>_program_<id>`. The description of the device
`var-…` or `prg-…` (not of its channels), as `listDevices` and `getDeviceDescription` answer it, has three fields
more:

| Field | Type | Meaning |
| --- | --- | --- |
| `LOGIC_REGA_ID` | integer | the object's id in the CCU's ReGa database - the id the CCU itself named for the variable or the program |
| `LOGIC_REGA_SERIAL` | string | the serial number the CCU went by: the SGTIN of its HmIP radio module (24 characters), else the serial number of its radio module (10 characters) - what `/var/board_sgtin` and `/var/board_serial` held there. Left out when the import could not learn it |
| `LOGIC_DESCRIPTION` | string | the description of the variable or the program as it is on the addon's page now: the CCU's until somebody changes it; empty when there is none |

- **Made here, no fields:** a variable or a program created on the addon's page has none of the three, and neither
  have the system values and the day amounts a device helper adds. Whether `LOGIC_REGA_ID` is there says whether
  the object came from a CCU.
- **Where the serial number comes from:** a system backup (`.sbk`) names it. For the database kept on the system it
  is this system's own - the same hardware the CCU ran on. A bare `homematic.regadom` does not say it; the field is
  then left out until a backup of the same CCU is imported. Imports made with 1.0.0-beta.6 or earlier did not note
  the serial number either: import the CCU once more, which updates the same files and adds it. Software that finds
  no serial number takes the system's own.
- **Home Assistant's keys** use the last ten characters of the serial number, in lower case.
- **The fields stay:** they come from the record of the imports (`imports/<source>.yaml` in the folder of programs
  and variables), which is part of the history, of every backup of the system and of what goes to a remote. They
  survive a restart, a restore and a version brought back. Renaming changes nothing - address and origin hang on the
  key - and another import of the same CCU keeps the ids. A variable or a program deleted here and created again
  under the same key counts as the imported one again, as another import would take it. The import keeps one record
  and is made for one CCU: after the import of a different CCU the serial number is that one's.
- **A change is reported, the device stays:** the three fields are not part of the `FIRMWARE` fingerprint. When one
  changes - the description was edited, an import added the serial number - the interface sends `updateDevice` with
  the device's address and the hint 0.

### <a id="interface-channel"></a>The channel a variable is assigned to
A variable [assigned to a channel](#var-channel) has one more field in the description of its device `var-…` (not of
its channels): `LOGIC_CHANNEL`, a string with the channel in the system's form - `HmIP-RF.0001D3C99C3C93:4`, the
interface and the address joined by a dot, as the system's metadata and the CCU's datapoint names write it. A
variable a device helper keeps has its helper's channel there. The field is left out when there is none, for every
variable, imported or made here. It is **not part of the `FIRMWARE` fingerprint**: when it changes, the interface
sends `updateDevice` with the device's address and the hint 0, and the device stays.

### <a id="interface-variable"></a>Datapoints of a system variable
| Datapoint | Type | Meaning |
| --- | --- | --- |
| `VALUE` | by the variable | the value; read, write, an event at every write |

- **Boolean** and **alarm:** `BOOL`. When the variable has texts of its own for false and true, they are in
  `VALUE_LIST`: the text for false first, then the one for true (empty where none is given). The value stays
  `true` or `false`.
- **Number:** `FLOAT` with the variable's unit, minimum and maximum.
- **Value list:** `ENUM` - the value is the entry's **number** (0 for the first), the entries are in `VALUE_LIST`.
  A write also takes the entry's text.
- **String:** `STRING`.

An **alarm variable** also has:

| Datapoint | Type | Meaning |
| --- | --- | --- |
| `ACKNOWLEDGE` | `ACTION` | acknowledges the alarm (write only) |
| `COUNT` | `INTEGER` | how often the alarm reported since it last went off |
| `FIRST` | `INTEGER` | when it first went off, Unix time in seconds (0: never) |
| `LAST` | `INTEGER` | the last write, Unix time in seconds (0: never) |

**Writing from outside:** a number outside minimum and maximum is refused, and so is an entry the list does not
have. A write triggers programs like a write on the page.

**System values** are devices too, whose `VALUE` can only be read: `var-alarm-messages` (the number of alarm
messages), `var-service-messages` (the number of service messages), `var-duty-cycle` (the duty cycle in percent),
`var-sun-azimuth` and `var-sun-elevation` (the sun's azimuth and elevation in degrees). A system value also has:

| Datapoint | Type | Meaning |
| --- | --- | --- |
| `VALUE_KNOWN` | `BOOL` | whether `VALUE` is a value; read, an event with every event of `VALUE` |

The number of service messages and the duty cycle are not known until the system has said them once, the sun's
position not without a [location](#time-location) and while the system's clock is not set. Until then `VALUE` is 0 - as
programs read it - and `VALUE_KNOWN` is `false`; your own software shows "no value" instead of 0. The number of alarm
messages is always known. A system variable always has a value and so has no `VALUE_KNOWN`.

### <a id="interface-program"></a>Datapoints of a program
| Datapoint | Type | Meaning |
| --- | --- | --- |
| `ACTIVE` | `BOOL` | active; read, write, an event when it is switched |
| `RUN` | `ACTION` | evaluates the program now with its conditions and runs what applies |
| `RUN_THEN` | `ACTION` | runs the first *Then* without looking at the conditions (the CCU's "Start") |
| `LAST_RUN` | `INTEGER` | the block that ran last (1 for the first; 0 for *Else* or none yet); read, an event when a block ran |
| `RUN_RESULT` | `INTEGER` | an event at every run: what it did - the number of the block that ran, 0 for *Else*, -1 when none ran |

`RUN` and `RUN_THEN` are taken only by a program that is **operable**. For any other, the description of the two
datapoints already says that they cannot be written (`OPERATIONS` 0).

**What a run did:** `RUN_RESULT` comes at every run of the program, whatever caused it - `RUN`, `RUN_THEN`, a
trigger, a time module -, also when no block ran (a condition that does not hold and no *Else*): then with -1, and
`LAST_RUN` stays as it was. After `RUN`, the program's next `RUN_RESULT` thus says whether and what it ran. The
datapoint is an event only: `getValue` refuses it, `getParamset` leaves it out. A run the [loop guard](#loop-guard) stops does not
happen and reports nothing.

### <a id="interface-using"></a>Which programs use a device
Software that is about to delete a device asks the interface which
programs use it: `listProgramsUsing(address)`. The address is the device's (`0001D3C99C3C93`: the device with all its
channels) or a channel's (`0001D3C99C3C93:1`), with the interface in front where the same address could be on another
one (`HmIP-RF/0001D3C99C3C93`). The answer is a list, sorted by key, with one struct per program that names the device
anywhere - a condition line, an activity, a computed value's input:

| Field | Type | Meaning |
| --- | --- | --- |
| `ADDRESS` | string | the program's device on this interface, `prg-<key>` |
| `KEY` | string | the program's key; the addon's page shows it at `/addons/logic/#/programs/<key>` |
| `NAME` | string | its name |
| `ACTIVE` | boolean | whether it is active |
| `INTERNAL` | boolean | whether it is marked internal |
| `DATAPOINTS` | array of strings | what it names of the device: `Interface/ADDRESS:CHANNEL/DATAPOINT`, or `Interface/ADDRESS:CHANNEL` for a whole channel |

A device no program names answers an empty list, whether the system has the device or not; an argument that is no
address is refused with the fault -32600. Through lite-rpc the call needs the right to administer devices
(`rpc:admin`), as every method the system does not know by name. The page's list narrowed to the device is
`/addons/logic/#/programs?device=<interface>/<address>` ([see above](#program-list-device)).

### <a id="interface-notes"></a>Notes for your own software
- The interface speaks XML-RPC as rfd and HmIPServer do: `init`, `listDevices`, `getDeviceDescription`,
  `getParamsetDescription`, `getParamset`, `getValue`, `setValue`, `putParamset`, `ping`, `system.listMethods`,
  `system.multicall`, and of its own [`listProgramsUsing`](#interface-using); events arrive as a `system.multicall` of `event` calls.
- In each of these `event` calls `methodName` comes first, its value without a type (`<value>event</value>`), the
  params after it; to XML-RPC both are a string. HmIPServer reads events only in this form. A subscriber that does
  not answer ten times in a row - an answer with an empty body counts as none - is dropped until it registers again
  with `init`.
- Nothing radio-specific exists: no service messages, no direct links, no `MASTER` parameters.
- Address the interface by its name `Logic` through lite-rpc, not by its port: the system reads the port from the
  addon's manifest and lists the interface in `InterfacesList.xml`. Until 1.0.0-beta.1 it was 39310, which lies in
  the range the system takes ports for outgoing connections from - another program's connection could hold it, and
  Logic then did not start.
- A device's `FIRMWARE` field is a fingerprint of its datapoints' description. Software that keeps descriptions
  per device type and firmware thus has the right one for every shape - a number with other limits, a list with
  other entries, other texts for true and false. Visible, internal and operable are part of the shape too. When
  the shape of a variable or a program changes, its device is reported as deleted and new - also to software that
  registers again after an update of the addon and still keeps the device with the old firmware.
