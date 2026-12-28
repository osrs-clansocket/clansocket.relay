export type Mount = (root: HTMLElement) => Promise<void> | void;

const EVERY_TAB = "*";
const mounts = new Map<string, Mount[]>();
const firsts = new Map<string, Mount[]>();

const add = function add(held: Map<string, Mount[]>, tab: string, mount: Mount): void {
    held.set(tab, [...(held.get(tab) ?? []), mount]);
};

const heldFor = function heldFor(held: ReadonlyMap<string, Mount[]>, tab: string): Mount[] {
    return [...(held.get(tab) ?? []), ...(held.get(EVERY_TAB) ?? [])];
};

export const onMount = function onMount(tab: string, mount: Mount): void {
    add(mounts, tab, mount);
};

export const onFirst = function onFirst(tab: string, mount: Mount): void {
    add(firsts, tab, mount);
};

export const mountsFor = function mountsFor(tab: string): Mount[] {
    return heldFor(mounts, tab);
};

export const firstsFor = function firstsFor(tab: string): Mount[] {
    return heldFor(firsts, tab);
};
