package roadbook

// Demo is an original training script, timed to telemetry.DemoSample.
func Demo() []Group {
	groups := []Group{
		{Distance: 0, Commands: []string{"Старт", "100 прямо"}},
		{Distance: 65, Commands: []string{"Правый 4", "длинный"}},
		{Distance: 165, Commands: []string{"Через перегиб", "левый 3"}},
		{Distance: 285, Commands: []string{"Правый 2", "не резать"}},
		{Distance: 375, Commands: []string{"Торможение", "остановка у знака"}},
		{Distance: 410, Commands: []string{"Разгон", "держись левее"}},
		{Distance: 510, Commands: []string{"Правый 5", "в левый 4"}},
		{Distance: 650, Commands: []string{"Шпилька налево", "выход шире"}},
		{Distance: 795, Commands: []string{"Через мост", "правый 3"}},
		{Distance: 930, Commands: []string{"Левый 4", "открывается"}},
		{Distance: 1060, Commands: []string{"Прямая", "80 до финиша"}},
		{Distance: 1142, Commands: []string{"Финиш", "остановка"}},
	}
	for i := range groups {
		for _, phrase := range groups[i].Commands {
			sign := SignFor(phrase)
			symbols := []Symbol{{ID: sign}}
			switch phrase {
			case "100 прямо":
				symbols = []Symbol{{ID: "distance", Value: "100"}, {ID: "straight"}}
			case "80 до финиша":
				symbols = []Symbol{{ID: "distance", Value: "80"}, {ID: "finish"}}
			case "длинный":
				symbols = []Symbol{{ID: "long", Role: "modifier"}}
			case "не резать", "выход шире", "открывается":
				symbols[0].Role = "modifier"
			case "остановка", "остановка у знака":
				symbols[0].ID = "stop"
			}
			groups[i].Signs = append(groups[i].Signs, sign)
			groups[i].Symbols = append(groups[i].Symbols, symbols)
		}
	}
	prepareCues(groups)
	return groups
}
