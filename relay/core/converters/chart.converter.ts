export const WIDTH = 600;
export const HEIGHT = 140;
export const PAD = 4;

export interface Point {
    readonly t: number;
    readonly v: number | null;
}

export const segments = function segments(points: readonly Point[], from: number, to: number, max: number): string[][] {
    const x = (t: number): number => PAD + ((t - from) / Math.max(to - from, 1)) * (WIDTH - 2 * PAD);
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
        run.push(`${x(point.t).toFixed(1)},${y(point.v).toFixed(1)}`);
    }
    if (run.length > 0) {
        runs.push(run);
    }
    return runs;
};
