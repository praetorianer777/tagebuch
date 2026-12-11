-- Relations are stored as English identifiers since the interface is no
-- longer German only.

-- +goose Up
UPDATE entry_persons SET relation = CASE relation
    WHEN 'vater' THEN 'father'
    WHEN 'mutter' THEN 'mother'
    WHEN 'sohn' THEN 'son'
    WHEN 'tochter' THEN 'daughter'
    WHEN 'kind' THEN 'child'
    WHEN 'bruder' THEN 'brother'
    WHEN 'schwester' THEN 'sister'
    WHEN 'grossvater' THEN 'grandfather'
    WHEN 'grossmutter' THEN 'grandmother'
    WHEN 'urgrossvater' THEN 'great-grandfather'
    WHEN 'urgrossmutter' THEN 'great-grandmother'
    WHEN 'ururgrossvater' THEN 'great-great-grandfather'
    WHEN 'ururgrossmutter' THEN 'great-great-grandmother'
    WHEN 'enkel' THEN 'grandson'
    WHEN 'enkelin' THEN 'granddaughter'
    WHEN 'onkel' THEN 'uncle'
    WHEN 'tante' THEN 'aunt'
    WHEN 'cousine' THEN 'cousin'
    WHEN 'neffe' THEN 'nephew'
    WHEN 'nichte' THEN 'niece'
    WHEN 'schwiegervater' THEN 'father-in-law'
    WHEN 'schwiegermutter' THEN 'mother-in-law'
    WHEN 'schwager' THEN 'brother-in-law'
    WHEN 'schwaegerin' THEN 'sister-in-law'
    WHEN 'haustier' THEN 'pet'
    WHEN 'sonstige' THEN 'other'
    WHEN 'unbekannt' THEN 'unknown'
    ELSE relation
END;

-- +goose Down
-- Female and male cousins were merged; going back makes all of them "cousin".
UPDATE entry_persons SET relation = CASE relation
    WHEN 'father' THEN 'vater'
    WHEN 'mother' THEN 'mutter'
    WHEN 'son' THEN 'sohn'
    WHEN 'daughter' THEN 'tochter'
    WHEN 'child' THEN 'kind'
    WHEN 'brother' THEN 'bruder'
    WHEN 'sister' THEN 'schwester'
    WHEN 'grandfather' THEN 'grossvater'
    WHEN 'grandmother' THEN 'grossmutter'
    WHEN 'great-grandfather' THEN 'urgrossvater'
    WHEN 'great-grandmother' THEN 'urgrossmutter'
    WHEN 'great-great-grandfather' THEN 'ururgrossvater'
    WHEN 'great-great-grandmother' THEN 'ururgrossmutter'
    WHEN 'grandson' THEN 'enkel'
    WHEN 'granddaughter' THEN 'enkelin'
    WHEN 'uncle' THEN 'onkel'
    WHEN 'aunt' THEN 'tante'
    WHEN 'nephew' THEN 'neffe'
    WHEN 'niece' THEN 'nichte'
    WHEN 'father-in-law' THEN 'schwiegervater'
    WHEN 'mother-in-law' THEN 'schwiegermutter'
    WHEN 'brother-in-law' THEN 'schwager'
    WHEN 'sister-in-law' THEN 'schwaegerin'
    WHEN 'pet' THEN 'haustier'
    WHEN 'other' THEN 'sonstige'
    WHEN 'unknown' THEN 'unbekannt'
    ELSE relation
END;
