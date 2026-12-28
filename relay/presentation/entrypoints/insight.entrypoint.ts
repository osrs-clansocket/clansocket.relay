import { learnWords } from "../../core/formatters/figure.formatter.ts";
import { field } from "../../core/readers/json.reader.ts";
import { connect } from "../../runtime/adapters/figure.adapter.ts";
import { protocol } from "../../runtime/caches/panel.cache.ts";
import { onMount } from "../../runtime/registries/tab.registry.ts";
import { live, received, repaint, stale, tick } from "../views/relay.view.ts";
import { start } from "../views/tab.view.ts";
import { mountCode } from "../views/code.view.ts";
import { mountDirectory } from "../views/consumer.view.ts";
import { mountGuide } from "../views/guide.view.ts";
import { mountHints } from "../views/hint.view.ts";
import { mountHistory } from "../views/history.view.ts";
import { mountOverview } from "../views/overview.view.ts";
import { mountReference } from "../views/reference.view.ts";
import { mountSequences } from "../views/sequence.view.ts";
import { mountStreams } from "../views/switch.view.ts";
import { mountTools } from "../views/key.view.ts";
import { watchFlow } from "../views/flow.view.ts";

onMount("*", repaint);
onMount("*", mountCode);
onMount("*", mountSequences);
onMount("*", mountGuide);
onMount("*", mountTools);
onMount("traffic", mountHints);
onMount("health", mountHints);
onMount("relay", mountHints);
onMount("overview", mountOverview);
onMount("stability", mountHistory);
onMount("consumers", mountDirectory);
onMount("plugin", mountStreams);
onMount("api", mountReference);

const open = async function open(): Promise<void> {
    learnWords(field(await protocol(), "words"));
    watchFlow();
    connect({ live, received, stale });
    tick();
    await start();
};

void open();
