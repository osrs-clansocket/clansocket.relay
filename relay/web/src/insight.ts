import {mountCode} from "./code.ts";
import {mountDirectory} from "./directory.ts";
import {watchFlow} from "./flow.ts";
import {mountGuide} from "./guide.ts";
import {mountHints} from "./hints.ts";
import {mountHistory} from "./history.ts";
import {connect, paint} from "./live.ts";
import {mountOverview} from "./overview.ts";
import {mountReference} from "./reference.ts";
import {mountSequences} from "./seq.ts";
import {mountStreams} from "./streams.ts";
import {onMount, start} from "./tabs.ts";
import {mountTools} from "./tools.ts";

onMount(
    "*",
    paint
);
onMount(
    "*",
    mountCode
);
onMount(
    "*",
    mountSequences
);
onMount(
    "*",
    mountGuide
);
onMount(
    "*",
    mountTools
);
onMount(
    "traffic",
    mountHints
);
onMount(
    "health",
    mountHints
);
onMount(
    "relay",
    mountHints
);
onMount(
    "overview",
    mountOverview
);
onMount(
    "stability",
    mountHistory
);
onMount(
    "consumers",
    mountDirectory
);
onMount(
    "plugin",
    mountStreams
);
onMount(
    "api",
    mountReference
);

watchFlow();
connect();
void start();
