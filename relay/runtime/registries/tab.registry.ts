export type Mount = (root: HTMLElement) => Promise<void> | void;

const EVERY_TAB = "*";
const mounts = new Map<string, Mount[]>();

export const onMount = function onMount(tab: string, mount: Mount): void {
    const list = mounts.get(tab) ?? [];
    list.push(mount);
    mounts.set(tab, list);
};

export const mountsFor = function mountsFor(tab: string): Mount[] {
    return [...(mounts.get(tab) ?? []), ...(mounts.get(EVERY_TAB) ?? [])];
};
