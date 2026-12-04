" The tour loads this only when the terminal supports color.
syntax clear
highlight PortfolioBanner cterm=bold ctermfg=cyan
highlight PortfolioName cterm=bold ctermfg=magenta
highlight PortfolioRole cterm=bold ctermfg=yellow
highlight PortfolioProject cterm=bold ctermfg=green
highlight PortfolioTech cterm=bold ctermfg=cyan

if getline(1) =~# '^ '
  syntax match PortfolioBanner /\%<8l.*/
endif
syntax match PortfolioName /\<\%(Amirkabir University of Technology\|Tehran Polytechnic\|Mohammadsaleh (Saleh) Molazade\|Divar\)\>/
syntax match PortfolioRole /\<\%(Computer Science student\|Software engineer\|software engineering intern\|teaching assistant\)\>/
syntax match PortfolioProject /\<\%(Bandit Wargame Solutions\|Shopping Mall System\|E2EE Messenger\|Coffee Market Place\)\>/
syntax match PortfolioTech /\<\%(Kubernetes\|Docker\|Python\|Java Swing\|Java\|Bash\|Linux\|Django\|GitHub\|LinkedIn\|Email\|Git\|Go\|AI\|C\)\>/
syntax match PortfolioTech /\<C++\ze\%($\|[^[:alnum:]_]\)/
