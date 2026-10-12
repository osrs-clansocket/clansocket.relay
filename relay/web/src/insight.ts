import { mountDirectory } from "./directory.ts";
import { mountHistory } from "./history.ts";
import { connect, paint } from "./live.ts";
import { mountOverview } from "./overview.ts";
import { mountReference } from "./reference.ts";
import { onMount, start } from "./tabs.ts";

onMount("*", paint);
onMount("overview", mountOverview);
onMount("stability", mountHistory);
onMount("consumers", mountDirectory);
onMount("api", mountReference);

connect();
void start();
