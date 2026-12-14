package gateway

import (
	"github.com/skinnykaen/robbo_student_personal_account.git/package/courses"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/db_client"
	"github.com/skinnykaen/robbo_student_personal_account.git/package/models"
	"go.uber.org/fx"
	"gorm.io/gorm"
	"log"
	"strconv"
)

type CoursesGatewayImpl struct {
	PostgresClient *db_client.PostgresClient
}

func (r *CoursesGatewayImpl) GetAccessCourseRelations(courseId string, parameter string) (
	courseRelations []*models.CourseRelationCore, err error,
) {
	var courseRelationsDb []*models.CourseRelationDB
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		if err = tx.Where("parameter = ? AND course_id = ?", parameter, courseId).
			Find(&courseRelationsDb).Error; err != nil {
			return
		}
		return
	})

	// TODO написать функцию которая принимает массив DBs и возвращает COREs во всех моделях
	for _, courseRelationDb := range courseRelationsDb {
		var courseRelationCore *models.CourseRelationCore

		courseRelationCore = courseRelationDb.ToCore()
		courseRelations = append(courseRelations, courseRelationCore)
	}
	return
}

type CoursesGatewayModule struct {
	fx.Out
	courses.Gateway
}

func SetupCoursesGateway(postgresClient db_client.PostgresClient) CoursesGatewayModule {
	return CoursesGatewayModule{
		Gateway: &CoursesGatewayImpl{PostgresClient: &postgresClient},
	}
}

func (r *CoursesGatewayImpl) DeleteAccessCourseRelationsByRobboUnitId(robboUnitId string) (err error) {
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		err = tx.Where("parameter = ? AND object_id", "robbo_unit", robboUnitId).Delete(&models.CourseRelationDB{}).Error
		return
	})
	return
}

func (r *CoursesGatewayImpl) DeleteAccessCourseRelationsByRobboGroupId(robboGroupId string) (err error) {
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		err = tx.Where("parameter = ? AND object_id", "robbo_group", robboGroupId).Delete(&models.CourseRelationDB{}).Error
		return
	})
	return
}

func (r *CoursesGatewayImpl) DeleteAccessCourseRelationsByStudentId(studentId string) (err error) {
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		err = tx.Where("parameter = ? AND object_id", "student", studentId).Delete(&models.CourseRelationDB{}).Error
		return
	})
	return
}

func (r *CoursesGatewayImpl) DeleteAccessCourseRelationsByTeacherId(teacherId string) (err error) {
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		err = tx.Where("parameter = ? AND object_id", "teacher", teacherId).Delete(&models.CourseRelationDB{}).Error
		return
	})
	return
}

func (r *CoursesGatewayImpl) DeleteAccessCourseRelationsByUnitAdminId(unitAdminId string) (err error) {
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		err = tx.Where("parameter = ? AND object_id", "unit_admin", unitAdminId).Delete(&models.CourseRelationDB{}).Error
		return
	})
	return
}

func (r *CoursesGatewayImpl) GetAccessCourseRelationsByCourseId(courseId string) (courseRelations []*models.CourseRelationCore, err error) {
	var courseRelationsDb []*models.CourseRelationDB
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		if err = tx.Where("course_id", courseId).Find(&courseRelationsDb).Error; err != nil {
			return
		}
		return
	})

	for _, courseRelationDb := range courseRelationsDb {
		var courseRelationCore *models.CourseRelationCore

		courseRelationCore = courseRelationDb.ToCore()
		courseRelations = append(courseRelations, courseRelationCore)
	}
	return
}

func (r *CoursesGatewayImpl) GetAccessCourseRelationsRobboGroups() (courseRelations []*models.CourseRelationCore, err error) {
	var courseRelationsDb []*models.CourseRelationDB
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		if err = tx.Where("parameter = ?", "robbo_group").Find(&courseRelationsDb).Error; err != nil {
			return
		}
		return
	})

	for _, courseRelationDb := range courseRelationsDb {
		var courseRelationCore *models.CourseRelationCore

		courseRelationCore = courseRelationDb.ToCore()
		courseRelations = append(courseRelations, courseRelationCore)
	}
	return
}

func (r *CoursesGatewayImpl) GetAccessCourseRelationsRobboUnits() (courseRelations []*models.CourseRelationCore, err error) {
	var courseRelationsDb []*models.CourseRelationDB
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		if err = tx.Where("parameter = ?", "robbo_unit").Find(&courseRelationsDb).Error; err != nil {
			return
		}
		return
	})

	for _, courseRelationDb := range courseRelationsDb {
		var courseRelationCore *models.CourseRelationCore

		courseRelationCore = courseRelationDb.ToCore()
		courseRelations = append(courseRelations, courseRelationCore)
	}
	return
}

func (r *CoursesGatewayImpl) GetAccessCourseRelationsStudents() (courseRelations []*models.CourseRelationCore, err error) {
	var courseRelationsDb []*models.CourseRelationDB
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		if err = tx.Where("parameter = ?", "student").Find(&courseRelationsDb).Error; err != nil {
			return
		}
		return
	})

	for _, courseRelationDb := range courseRelationsDb {
		var courseRelationCore *models.CourseRelationCore

		courseRelationCore = courseRelationDb.ToCore()
		courseRelations = append(courseRelations, courseRelationCore)
	}
	return
}

func (r *CoursesGatewayImpl) GetAccessCourseRelationsTeachers() (courseRelations []*models.CourseRelationCore, err error) {
	var courseRelationsDb []*models.CourseRelationDB
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		if err = tx.Where("parameter = ?", "teacher").Find(&courseRelationsDb).Error; err != nil {
			return
		}
		return
	})

	for _, courseRelationDb := range courseRelationsDb {
		var courseRelationCore *models.CourseRelationCore

		courseRelationCore = courseRelationDb.ToCore()
		courseRelations = append(courseRelations, courseRelationCore)
	}
	return
}

func (r *CoursesGatewayImpl) GetAccessCourseRelationsUnitAdmins() (courseRelations []*models.CourseRelationCore, err error) {
	var courseRelationsDb []*models.CourseRelationDB
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		if err = tx.Where("parameter = ?", "unit_admin").Find(&courseRelationsDb).Error; err != nil {
			return
		}
		return
	})

	for _, courseRelationDb := range courseRelationsDb {
		var courseRelationCore *models.CourseRelationCore

		courseRelationCore = courseRelationDb.ToCore()
		courseRelations = append(courseRelations, courseRelationCore)
	}
	return
}

func (r *CoursesGatewayImpl) GetAccessCourseRelationsByRobboUnitId(robboUnitId string) (courseRelations []*models.CourseRelationCore, err error) {
	var courseRelationsDb []*models.CourseRelationDB
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		if err = tx.Where("parameter = ? AND object_id = ?", "robbo_unit", robboUnitId).Find(&courseRelationsDb).Error; err != nil {
			return
		}
		return
	})

	for _, courseRelationDb := range courseRelationsDb {
		var courseRelationCore *models.CourseRelationCore

		courseRelationCore = courseRelationDb.ToCore()
		courseRelations = append(courseRelations, courseRelationCore)
	}
	return
}

func (r *CoursesGatewayImpl) GetAccessCourseRelationsByRobboGroupId(robboGroupId string) (courseRelations []*models.CourseRelationCore, err error) {
	var courseRelationsDb []*models.CourseRelationDB
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		if err = tx.Where("parameter = ? AND object_id = ?", "robbo_group", robboGroupId).Find(&courseRelationsDb).Error; err != nil {
			return
		}
		return
	})

	for _, courseRelationDb := range courseRelationsDb {
		var courseRelationCore *models.CourseRelationCore

		courseRelationCore = courseRelationDb.ToCore()
		courseRelations = append(courseRelations, courseRelationCore)
	}
	return
}

func (r *CoursesGatewayImpl) GetAccessCourseRelationsByStudentId(studentId string) (courseRelations []*models.CourseRelationCore, err error) {
	var courseRelationsDb []*models.CourseRelationDB
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		if err = tx.Where("parameter = ? AND object_id = ?", "student", studentId).Find(&courseRelationsDb).Error; err != nil {
			return
		}
		return
	})

	for _, courseRelationDb := range courseRelationsDb {
		var courseRelationCore *models.CourseRelationCore

		courseRelationCore = courseRelationDb.ToCore()
		courseRelations = append(courseRelations, courseRelationCore)
	}
	return
}

func (r *CoursesGatewayImpl) GetAccessCourseRelationsByTeacherId(teacherId string) (courseRelations []*models.CourseRelationCore, err error) {
	var courseRelationsDb []*models.CourseRelationDB
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		if err = tx.Where("parameter = ? AND object_id = ?", "teacher", teacherId).Find(&courseRelationsDb).Error; err != nil {
			return
		}
		return
	})

	for _, courseRelationDb := range courseRelationsDb {
		var courseRelationCore *models.CourseRelationCore

		courseRelationCore = courseRelationDb.ToCore()
		courseRelations = append(courseRelations, courseRelationCore)
	}
	return
}

func (r *CoursesGatewayImpl) GetAccessCourseRelationsByUnitAdminId(unitAdminId string) (courseRelations []*models.CourseRelationCore, err error) {
	var courseRelationsDb []*models.CourseRelationDB
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		if err = tx.Where("parameter = ? AND object_id = ?", "unit_admin", unitAdminId).Find(&courseRelationsDb).Error; err != nil {
			return
		}
		return
	})

	for _, courseRelationDb := range courseRelationsDb {
		var courseRelationCore *models.CourseRelationCore

		courseRelationCore = courseRelationDb.ToCore()
		courseRelations = append(courseRelations, courseRelationCore)
	}
	return
}

func (r *CoursesGatewayImpl) CreateAccessCourseRelation(courseRelation *models.CourseRelationCore) (newCourseRelation *models.CourseRelationCore, err error) {
	courseRelationDb := models.CourseRelationDB{}
	courseRelationDb.FromCore(courseRelation)
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		err = tx.Create(&courseRelationDb).Error
		if err != nil {
			log.Println(err)
			return
		}
		return
	})
	newCourseRelation = courseRelationDb.ToCore()
	return
}

func (r *CoursesGatewayImpl) DeleteAccessCourseRelationById(courseRelationId string) (id string, err error) {
	courseRelationDb := models.CourseRelationDB{}
	err = r.PostgresClient.Db.Transaction(func(tx *gorm.DB) (err error) {
		err = tx.Model(&courseRelationDb).Where("id = ?", courseRelationId).First(&models.CourseRelationDB{}).Delete(&models.CourseRelationDB{}).Error
		if err != nil {
			log.Println(err)
			return
		}
		return
	})
	if err != nil {
		log.Println(err)
		return
	}
	id = strconv.FormatUint(uint64(courseRelationDb.ID), 10)
	return
}
