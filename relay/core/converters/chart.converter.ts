export const WIDTH = 600;
export const HEIGHT = 140;
export const PAD = 4;
export const MARK = 14;

export interface Point {
    readonly t: number;
    readonly v: number | null;
}

export const across = function across(t: number, from: number, to: number): number {
    return PAD + ((t - from) / Math.max(to - from, 1)) * (WIDTH - 2 * PAD);
};

export const segments = function segments(points: readonly Point[], from: number, to: number, max: number): string[][] {
    const y = (v: number): number => HEIGHT - PAD - (v / max) * (HEIGHT - 2 * PAD);
    const runs: string[][] = [];
    let run: string[] = [];
    for (const point of points) {
        if (point.v === null) {
            if (run.length > 0) {
                runs.push(run);
            }
            run = [];
            continue;
        }
        run.push(`${across(point.t, from, to).toFixed(1)},${y(point.v).toFixed(1)}`);
    }
    if (run.length > 0) {
        runs.push(run);
    }
    return runs;
};
