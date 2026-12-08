"""Generate shell completion definitions from the available CLI flags."""


def script(shell, flags):
    if shell == "bash":
        options = " ".join(flags)
        return (
            '_clip_python() {\n'
            '    local current="${COMP_WORDS[COMP_CWORD]}"\n'
            f'    if [[ "$current" == -* ]]; then COMPREPLY=( $(compgen -W "{options}" -- "$current") ); fi\n'
            '}\ncomplete -o default -F _clip_python clip-python\n'
        )
    if shell == "zsh":
        options = " ".join(f"'{flag}'" for flag in flags)
        return f"#compdef clip-python\n_arguments {options} '*:file:_files'\n"
    if shell == "fish":
        return "".join(f"complete -c clip-python -l {flag[2:]}\n" for flag in flags)
    options = ", ".join(f"'{flag}'" for flag in flags)
    return (
        "Register-ArgumentCompleter -Native -CommandName clip-python -ScriptBlock {\n"
        "    param($wordToComplete)\n"
        f'    @({options}) | Where-Object {{ $_.StartsWith($wordToComplete) }}\n'
        "}\n"
    )
