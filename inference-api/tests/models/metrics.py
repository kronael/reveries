from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class Metrics:
    recall5: float
    top1: bool
    f1: float
    top5: list[int]


def measure(scores: list[float], relevant: set[int], cutoff: float) -> Metrics:
    assert relevant
    order = sorted(range(len(scores)), key=lambda index: -scores[index])
    top5 = order[:5]
    selected = {index for index, score in enumerate(scores) if score >= cutoff}
    correct = len(selected & relevant)
    f1 = 2 * correct / (len(selected) + len(relevant))
    return Metrics(
        len(set(top5) & relevant) / len(relevant),
        order[0] in relevant,
        f1,
        top5,
    )
