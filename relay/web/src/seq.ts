const STEP_MS = 900;
const timers = new WeakMap<HTMLElement, number>();

function messages (figure: HTMLElement): SVGGElement[] {

    return [...figure.querySelectorAll<SVGGElement>("[data-at]")];

}

function stage (figure: HTMLElement, at: number): void {

    for (const message of messages(figure)) {

        const step = Number(message.dataset["at"]);
        message.classList.toggle(
            "is-on",
            step <= at
        );
        message.classList.toggle(
            "is-now",
            step === at
        );

    }

}

function finish (figure: HTMLElement): void {

    figure.classList.remove("seq--playing");
    for (const message of messages(figure)) {

        message.classList.remove(
            "is-on",
            "is-now"
        );

    }

}

export function play (figure: HTMLElement): void {

    window.clearTimeout(timers.get(figure));
    const last = messages(figure).length;
    figure.classList.add("seq--playing");
    let at = 0;
    const next = (): void => {

        at += 1;
        if (at > last) {

            finish(figure);
            return;

        }
        stage(
            figure,
            at
        );
        timers.set(
            figure,
            window.setTimeout(
                next,
                STEP_MS
            )
        );

    };
    next();

}

export function mountSequences (root: HTMLElement): void {

    for (const figure of root.querySelectorAll<HTMLElement>("[data-seq]")) {

        if (figure.querySelector(".seq__play") !== null) {

            continue;

        }
        const button = document.createElement("button");
        button.type = "button";
        button.className = "button seq__play";
        button.textContent = "Play the steps";
        button.addEventListener(
            "click",
            () => {

                play(figure);

            }
        );
        figure.querySelector("figcaption")?.append(button);

    }

}
