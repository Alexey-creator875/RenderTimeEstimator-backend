package main

import (
	"log"
	"math/rand"
	"time"

	"RenderTimeEstimator/internal/app/ds"
	"RenderTimeEstimator/internal/app/dsn"

	"github.com/go-faker/faker/v4"
	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal(err)
	}

	db, err := gorm.Open(postgres.Open(dsn.FromEnv()), &gorm.Config{})
	if err != nil {
		log.Fatal("failed to connect database")
	}

	log.Println("Seeding database...")

	numEntries := 100000

	var users []ds.User

	err = db.Find(&users).Error
	if err != nil {
		log.Fatal(err)
	}

	if len(users) == 0 {
		log.Fatal("В базе данных нет пользователей")
	}

	var renderServerUnits []ds.RenderServerUnit


	err = db.
		Where("status = ?", "published").
		Find(&renderServerUnits).
		Error

	if err != nil {
		log.Fatal(err)
	}

	if len(renderServerUnits) == 0 {
		log.Fatal("В базе данных нет опубликованных серверов")
	}

	cores := []int{4, 8, 12, 16, 24, 32, 48, 64, 96, 128}

	for i := range numEntries {
		server := renderServerUnits[rand.Intn(len(renderServerUnits))]

		createdAt := time.Now().AddDate(0, 0, -rand.Intn(365))

		newEntry := ds.RenderServerUnit{
			Processor: server.Processor,
			Status:    "published",
			Image:     server.Image,
			Video:     server.Video,
			Cores:     cores[rand.Intn(len(cores))],
			RAM:       rand.Intn(121) + 8,
			CreatedAt: createdAt,
			CreatorID: users[rand.Intn(len(users))].ID,
			FormedAt:  createdAt,
		}

		err = faker.FakeData(&newEntry.Description)
		if err != nil {
			log.Fatal(err)
		}

		err = db.Create(&newEntry).Error
		if err != nil {
			log.Fatalf("Ошибка создания сервера: %v", err)
		}

		if (i + 1) % 1000 == 0 {
			log.Printf("Создано %d из %d серверов", i + 1, numEntries)
		}
	}

	log.Println("Генерация данных завершена")
}
