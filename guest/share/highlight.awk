# Highlight only known public portfolio terms; leave the source files plain text.
BEGIN {
    names = "Amirkabir University of Technology|Tehran Polytechnic|Mohammadsaleh \\(Saleh\\) Molazade|Divar"
    roles = "Computer Science student|Software engineer|software engineering intern|teaching assistant"
    tech = "Kubernetes|Docker|Python|Java Swing|Java|C\\+\\+|Bash|Linux|Django|GitHub|LinkedIn|Email|Git|Go|AI|C"
    projects = "Bandit Wargame Solutions|Shopping Mall System|E2EE Messenger|Coffee Market Place"
    pattern = names "|" roles "|" projects "|" tech
    reset = "\033[0m"
}
{
    if (NR <= 7 && $0 ~ /^ /) {
        print "\033[1;36m" $0 reset
        next
    }
    rest = $0
    while (match(rest, pattern)) {
        word = substr(rest, RSTART, RLENGTH)
        # Do not highlight a short technology name inside an unrelated word.
        before = RSTART > 1 ? substr(rest, RSTART - 1, 1) : ""
        after = substr(rest, RSTART + RLENGTH, 1)
        if (before ~ /[[:alnum:]_]/ || after ~ /[[:alnum:]_]/) {
            printf "%s", substr(rest, 1, RSTART)
            rest = substr(rest, RSTART + 1)
            continue
        }
        if (word ~ "^(" names ")$") color = "\033[1;35m"
        else if (word ~ "^(" roles ")$") color = "\033[1;33m"
        else if (word ~ "^(" projects ")$") color = "\033[1;32m"
        else color = "\033[1;36m"
        printf "%s%s%s%s", substr(rest, 1, RSTART - 1), color, word, reset
        rest = substr(rest, RSTART + RLENGTH)
    }
    print rest
}
